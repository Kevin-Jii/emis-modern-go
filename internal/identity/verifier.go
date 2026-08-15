// Package identity defines the authentication contract consumed by business services.
package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"emis-unified-go/internal/model"
	"emis-unified-go/internal/platformauth"
)

var ErrInactiveToken = errors.New("access token is inactive")

type Verifier interface {
	Verify(context.Context, string) (model.User, error)
}

type SessionRepository interface {
	TokenUser(context.Context, string) (model.User, error)
}

type LocalVerifier struct {
	tokens   *platformauth.Manager
	sessions SessionRepository
}

func NewLocalVerifier(tokens *platformauth.Manager, sessions SessionRepository) *LocalVerifier {
	return &LocalVerifier{tokens: tokens, sessions: sessions}
}

func (v *LocalVerifier) Verify(ctx context.Context, value string) (model.User, error) {
	if v == nil || v.sessions == nil || strings.TrimSpace(value) == "" {
		return model.User{}, ErrInactiveToken
	}
	sessionID := value
	if v.tokens != nil {
		if claims, err := v.tokens.Parse(value); err == nil {
			sessionID = claims.ID
		} else if strings.Count(value, ".") == 2 {
			return model.User{}, ErrInactiveToken
		}
	}
	user, err := v.sessions.TokenUser(ctx, sessionID)
	if err != nil {
		return model.User{}, fmt.Errorf("%w: %v", ErrInactiveToken, err)
	}
	return user, nil
}

type RemoteVerifier struct {
	endpoint     string
	serviceToken string
	client       *http.Client
}

func NewRemoteVerifier(endpoint, serviceToken string) (*RemoteVerifier, error) {
	parsed, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return nil, errors.New("auth introspection URL must be an absolute HTTP URL")
	}
	return &RemoteVerifier{
		endpoint: parsed.String(), serviceToken: strings.TrimSpace(serviceToken),
		client: &http.Client{
			Timeout: 5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

func (v *RemoteVerifier) Verify(ctx context.Context, value string) (model.User, error) {
	if v == nil || strings.TrimSpace(value) == "" {
		return model.User{}, ErrInactiveToken
	}
	form := url.Values{"token": {value}}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, v.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return model.User{}, err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if v.serviceToken != "" {
		request.Header.Set("X-EMIS-Service-Token", v.serviceToken)
	}
	response, err := v.client.Do(request)
	if err != nil {
		return model.User{}, fmt.Errorf("introspect access token: %w", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return model.User{}, fmt.Errorf("introspect access token: platform returned %s", response.Status)
	}
	var payload introspectionResponse
	decoder := json.NewDecoder(io.LimitReader(response.Body, 1<<20))
	if err := decoder.Decode(&payload); err != nil {
		return model.User{}, fmt.Errorf("decode token introspection: %w", err)
	}
	if !payload.Active || payload.Identity.UserID <= 0 {
		return model.User{}, ErrInactiveToken
	}
	return payload.Identity.User(), nil
}

type introspectionResponse struct {
	Active   bool                  `json:"active"`
	Identity introspectionIdentity `json:"identity"`
}

type introspectionIdentity struct {
	UserID             int64                            `json:"userId"`
	Username           string                           `json:"userName"`
	EmployeeNo         string                           `json:"employeeNo"`
	RealName           string                           `json:"empName"`
	DeptID             int64                            `json:"deptId"`
	DeptName           string                           `json:"deptName"`
	Roles              []string                         `json:"roles"`
	Permissions        []string                         `json:"permissions"`
	ProjectRoles       map[int64][]string               `json:"projectRoles"`
	ProjectPermissions map[int64][]string               `json:"projectPermissions"`
	ProjectAdmins      map[int64]bool                   `json:"projectAdmins"`
	ProjectMenuGrants  map[int64]map[int64]uint64       `json:"projectMenuGrants"`
	ProjectRoleIDs     map[int64][]int64                `json:"projectRoleIds"`
	ProjectDataScopes  map[int64][]model.DataScopeGrant `json:"projectDataScopes"`
}

func (identity introspectionIdentity) User() model.User {
	return model.User{
		ID: identity.UserID, Username: identity.Username, EmployeeNo: identity.EmployeeNo,
		RealName: identity.RealName, DeptID: identity.DeptID, DeptName: identity.DeptName,
		Roles: identity.Roles, Permissions: identity.Permissions,
		ProjectRoles: identity.ProjectRoles, ProjectPermissions: identity.ProjectPermissions,
		ProjectAdmins: identity.ProjectAdmins, ProjectMenuGrants: identity.ProjectMenuGrants,
		ProjectRoleIDs: identity.ProjectRoleIDs, ProjectDataScopes: identity.ProjectDataScopes,
	}
}

func HasProjectAccess(user model.User, projectID int64) bool {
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
