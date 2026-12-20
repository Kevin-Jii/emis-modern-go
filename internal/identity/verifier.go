// Package identity defines the authentication contract consumed by business services.
package identity

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/platformauth"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// introspection 缓存口径（2026-12-17 拍板）：成功结果缓存 60 秒，
// 即权限回收最长延迟 60 秒生效；失败（inactive）只缓存 5 秒；
// platform 不可达时已缓存身份可陈旧续用最长 5 分钟，超时 fail-closed。
var (
	introspectionCacheTTL     = 60 * time.Second
	introspectionNegativeTTL  = 5 * time.Second
	introspectionStaleMaxAge  = 5 * time.Minute
	introspectionRetryBackoff = 200 * time.Millisecond
)

var ErrInactiveToken = errors.New("access token is inactive")

type Verifier interface {
	Verify(context.Context, string) (Principal, error)
}

type SessionRepository interface {
	TokenUser(context.Context, string) (Principal, error)
}

type LocalVerifier struct {
	tokens   *platformauth.Manager
	sessions SessionRepository
}

func NewLocalVerifier(tokens *platformauth.Manager, sessions SessionRepository) *LocalVerifier {
	return &LocalVerifier{tokens: tokens, sessions: sessions}
}

func (v *LocalVerifier) Verify(ctx context.Context, value string) (Principal, error) {
	if v == nil || v.sessions == nil || strings.TrimSpace(value) == "" {
		return Principal{}, ErrInactiveToken
	}
	sessionID := value
	if v.tokens != nil {
		if claims, err := v.tokens.Parse(value); err == nil {
			sessionID = claims.ID
		} else if strings.Count(value, ".") == 2 {
			return Principal{}, ErrInactiveToken
		}
	}
	user, err := v.sessions.TokenUser(ctx, sessionID)
	if err != nil {
		return Principal{}, fmt.Errorf("%w: %v", ErrInactiveToken, err)
	}
	return user, nil
}

type RemoteVerifier struct {
	endpoint     string
	serviceToken string
	audience     string
	client       *http.Client
	now          func() time.Time

	mu       sync.Mutex
	cache    map[string]remoteCacheEntry
	inflight map[string]*remoteCall

	jwks          map[string]ed25519.PublicKey
	jwksFetchedAt time.Time
}

type remoteCacheEntry struct {
	user      Principal
	inactive  bool
	fetchedAt time.Time
}

type remoteCall struct {
	done chan struct{}
	user Principal
	err  error
}

func NewRemoteVerifier(endpoint, serviceToken string) (*RemoteVerifier, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("auth introspection URL must be an absolute HTTP URL")
	}
	return &RemoteVerifier{
		endpoint: parsed.String(), serviceToken: strings.TrimSpace(serviceToken),
		now: time.Now, cache: map[string]remoteCacheEntry{}, inflight: map[string]*remoteCall{},
		client: &http.Client{
			Timeout: 2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// WithAudience 设置本服务期望的 JWT aud（如 emis-emergency）。
// 未设置时按旧口径 emis-services 处理。
func (v *RemoteVerifier) WithAudience(audience string) *RemoteVerifier {
	if v != nil && strings.TrimSpace(audience) != "" {
		v.audience = strings.TrimSpace(audience)
	}
	return v
}

func (v *RemoteVerifier) Verify(ctx context.Context, value string) (Principal, error) {
	if v == nil || strings.TrimSpace(value) == "" {
		return Principal{}, ErrInactiveToken
	}
	key := tokenCacheKey(value)
	now := v.now()

	v.mu.Lock()
	if entry, ok := v.cache[key]; ok {
		age := now.Sub(entry.fetchedAt)
		if entry.inactive && age < introspectionNegativeTTL {
			v.mu.Unlock()
			return Principal{}, ErrInactiveToken
		}
		if !entry.inactive && age < introspectionCacheTTL {
			user := entry.user
			v.mu.Unlock()
			return user, nil
		}
	}
	if call, ok := v.inflight[key]; ok {
		// 防击穿：同 token 并发请求合并为一次 introspection。
		v.mu.Unlock()
		select {
		case <-call.done:
			return call.user, call.err
		case <-ctx.Done():
			return Principal{}, ctx.Err()
		}
	}
	call := &remoteCall{done: make(chan struct{})}
	v.inflight[key] = call
	v.mu.Unlock()

	var user Principal
	var err error
	if localErr := v.verifyJWTLocally(ctx, value); localErr != nil {
		err = localErr
	} else {
		user, err = v.introspect(ctx, value)
	}

	v.mu.Lock()
	if err == nil {
		v.cache[key] = remoteCacheEntry{user: user, fetchedAt: v.now()}
	} else if errors.Is(err, ErrInactiveToken) {
		v.cache[key] = remoteCacheEntry{inactive: true, fetchedAt: v.now()}
	} else if entry, ok := v.cache[key]; ok && !entry.inactive &&
		v.now().Sub(entry.fetchedAt) < introspectionStaleMaxAge {
		// platform 故障时陈旧续用，超过上限 fail-closed。
		user, err = entry.user, nil
	}
	delete(v.inflight, key)
	call.user, call.err = user, err
	close(call.done)
	v.mu.Unlock()
	return user, err
}

func tokenCacheKey(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

// introspect 调用 platform introspection；传输错误或 5xx 最多重试 1 次，
// 不放大 platform 故障。inactive 是明确结论，不重试。
func (v *RemoteVerifier) introspect(ctx context.Context, value string) (Principal, error) {
	user, err := v.introspectOnce(ctx, value)
	if err == nil || errors.Is(err, ErrInactiveToken) || ctx.Err() != nil {
		return user, err
	}
	select {
	case <-time.After(introspectionRetryBackoff):
	case <-ctx.Done():
		return Principal{}, ctx.Err()
	}
	return v.introspectOnce(ctx, value)
}

func (v *RemoteVerifier) introspectOnce(ctx context.Context, value string) (Principal, error) {
	form := url.Values{"token": {value}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return Principal{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if v.serviceToken != "" {
		request.Header.Set("X-EMIS-Service-Token", v.serviceToken)
	}
	if requestID := logging.RequestID(ctx); requestID != "" {
		request.Header.Set("X-Request-ID", requestID)
	}
	response, err := v.client.Do(request)
	if err != nil {
		return Principal{}, fmt.Errorf("introspect access token: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return Principal{}, fmt.Errorf("introspect access token: platform returned %s", response.Status)
	}
	var payload introspectionResponse
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&payload); err != nil {
		return Principal{}, fmt.Errorf("decode token introspection: %w", err)
	}
	if !payload.Active || payload.Identity.UserID <= 0 {
		return Principal{}, ErrInactiveToken
	}
	return payload.Identity.Principal(), nil
}

type introspectionResponse struct {
	Active   bool                  `json:"active"`
	Identity introspectionIdentity `json:"identity"`
}

type introspectionIdentity struct {
	UserID             int64                      `json:"userId"`
	Username           string                     `json:"userName"`
	EmployeeNo         string                     `json:"employeeNo"`
	RealName           string                     `json:"empName"`
	DeptID             int64                      `json:"deptId"`
	DeptName           string                     `json:"deptName"`
	CampusIDs          []int64                    `json:"campusIds"`
	DefaultCampusID    int64                      `json:"defaultCampusId"`
	Roles              []string                   `json:"roles"`
	Permissions        []string                   `json:"permissions"`
	ProjectRoles       map[int64][]string         `json:"projectRoles"`
	ProjectPermissions map[int64][]string         `json:"projectPermissions"`
	ProjectAdmins      map[int64]bool             `json:"projectAdmins"`
	ProjectMenuGrants  map[int64]map[int64]uint64 `json:"projectMenuGrants"`
	ProjectRoleIDs     map[int64][]int64          `json:"projectRoleIds"`
	ProjectDataScopes  map[int64][]DataScopeGrant `json:"projectDataScopes"`
	ProjectRoleGrants  map[int64][]RoleGrant      `json:"projectRoleGrants"`
}

func (identity introspectionIdentity) Principal() Principal {
	return Principal{
		ID: identity.UserID, Username: identity.Username, EmployeeNo: identity.EmployeeNo,
		RealName: identity.RealName, DeptID: identity.DeptID, DeptName: identity.DeptName,
		CampusIDs: identity.CampusIDs, DefaultCampusID: identity.DefaultCampusID,
		Roles: identity.Roles, Permissions: identity.Permissions,
		ProjectRoles: identity.ProjectRoles, ProjectPermissions: identity.ProjectPermissions,
		ProjectAdmins: identity.ProjectAdmins, ProjectMenuGrants: identity.ProjectMenuGrants,
		ProjectRoleIDs: identity.ProjectRoleIDs, ProjectDataScopes: identity.ProjectDataScopes,
		ProjectRoleGrants: identity.ProjectRoleGrants,
	}
}

func HasProjectAccess(user Principal, projectID int64) bool {
	if projectID <= 0 {
		return false
	}
	if user.ProjectAdmins[0] || user.ProjectAdmins[projectID] {
		return true
	}
	return len(user.ProjectRoles[projectID]) > 0 || len(user.ProjectPermissions[projectID]) > 0 || len(user.ProjectMenuGrants[projectID]) > 0
}

func ProjectID(value string) (int64, error) {
	projectID, err := strconv.ParseInt(strings.TrimSpace(value), 10, 64)
	if err != nil || projectID <= 0 {
		return 0, errors.New("invalid project ID")
	}
	return projectID, nil
}
