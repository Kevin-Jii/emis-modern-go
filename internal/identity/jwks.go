package identity

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// JWKS 本地验签：JWT 形态的 token 先在本地验签名/过期/iss/aud，
// 明确无效的直接拒绝、不打 introspection；JWKS 拉取失败时回退
// introspection，不因 platform 短暂不可达误杀。权限仍以
// introspection（60 秒缓存）为准，本地验签不替代授权判断。
var (
	jwksRefreshInterval = 10 * time.Minute
	expectedIssuer      = "emis-platform"
)

// serviceAudiences 是 aud 按服务区分后的全部服务 aud。
var serviceAudiences = map[string]bool{
	"emis-platform": true, "emis-emergency": true,
	"emis-firstaid": true, "emis-aesthetic": true, "emis-forms": true,
}

type jwksDocument struct {
	Keys []struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		Kid string `json:"kid"`
		X   string `json:"x"`
	} `json:"keys"`
}

func (v *RemoteVerifier) jwksURL() string {
	parsed, err := url.Parse(v.endpoint)
	if err != nil || parsed.Host == "" {
		return ""
	}
	return parsed.Scheme + "://" + parsed.Host + "/.well-known/jwks.json"
}

// verifyJWTLocally 返回 nil 表示本地验签通过或无法判断（回退
// introspection）；返回 ErrInactiveToken 表示明确无效。
func (v *RemoteVerifier) verifyJWTLocally(ctx context.Context, value string) error {
	if strings.Count(value, ".") != 2 {
		return nil // 非 JWT 形态（旧 session token），交给 introspection
	}
	keys, err := v.jwksKeys(ctx, false)
	if err != nil || len(keys) == 0 {
		return nil
	}
	claims := jwt.RegisteredClaims{}
	_, parseErr := jwt.ParseWithClaims(value, &claims, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		key, ok := keys[kid]
		if !ok {
			return nil, fmt.Errorf("unknown kid %q", kid)
		}
		return key, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(expectedIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(5*time.Second),
	)
	if parseErr == nil {
		return v.checkAudience(claims.Audience)
	}
	if errors.Is(parseErr, jwt.ErrTokenExpired) || errors.Is(parseErr, jwt.ErrTokenNotValidYet) ||
		errors.Is(parseErr, jwt.ErrTokenSignatureInvalid) || errors.Is(parseErr, jwt.ErrTokenInvalidIssuer) ||
		errors.Is(parseErr, jwt.ErrTokenInvalidAudience) || errors.Is(parseErr, jwt.ErrTokenMalformed) {
		// 未知 kid 可能是密钥轮换，刷新一次 JWKS 再判。
		if strings.Contains(parseErr.Error(), "unknown kid") {
			if refreshed, refreshErr := v.jwksKeys(ctx, true); refreshErr == nil && len(refreshed) > 0 {
				return v.verifyWithKeys(value, refreshed)
			}
			return nil
		}
		return ErrInactiveToken
	}
	return nil
}

func (v *RemoteVerifier) verifyWithKeys(value string, keys map[string]ed25519.PublicKey) error {
	claims := jwt.RegisteredClaims{}
	_, err := jwt.ParseWithClaims(value, &claims, func(token *jwt.Token) (any, error) {
		kid, _ := token.Header["kid"].(string)
		key, ok := keys[kid]
		if !ok {
			return nil, fmt.Errorf("unknown kid %q", kid)
		}
		return key, nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(expectedIssuer),
		jwt.WithExpirationRequired(),
		jwt.WithLeeway(5*time.Second),
	)
	if err != nil {
		return ErrInactiveToken
	}
	return v.checkAudience(claims.Audience)
}

// checkAudience：token 带服务 aud 但不含本服务 aud 时明确拒绝
// （防跨服务误用）；只有旧 aud 的存量 token 回退 introspection。
func (v *RemoteVerifier) checkAudience(audiences []string) error {
	own := v.audience
	if own == "" {
		return nil
	}
	hasServiceAudience := false
	for _, audience := range audiences {
		if audience == own {
			return nil
		}
		if serviceAudiences[audience] {
			hasServiceAudience = true
		}
	}
	if hasServiceAudience {
		return ErrInactiveToken
	}
	return nil
}

func (v *RemoteVerifier) jwksKeys(ctx context.Context, force bool) (map[string]ed25519.PublicKey, error) {
	v.mu.Lock()
	if !force && len(v.jwks) > 0 && v.now().Sub(v.jwksFetchedAt) < jwksRefreshInterval {
		keys := v.jwks
		v.mu.Unlock()
		return keys, nil
	}
	v.mu.Unlock()

	endpoint := v.jwksURL()
	if endpoint == "" {
		return nil, errors.New("jwks url unavailable")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	response, err := v.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return nil, fmt.Errorf("jwks: platform returned %s", response.Status)
	}
	var document jwksDocument
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&document); err != nil {
		return nil, err
	}
	keys := map[string]ed25519.PublicKey{}
	for _, key := range document.Keys {
		if key.Kty != "OKP" || key.Crv != "Ed25519" || key.Kid == "" {
			continue
		}
		raw, err := base64.RawURLEncoding.DecodeString(key.X)
		if err != nil || len(raw) != ed25519.PublicKeySize {
			continue
		}
		keys[key.Kid] = ed25519.PublicKey(raw)
	}
	if len(keys) == 0 {
		return nil, errors.New("jwks contains no usable keys")
	}
	v.mu.Lock()
	v.jwks = keys
	v.jwksFetchedAt = v.now()
	v.mu.Unlock()
	return keys, nil
}
