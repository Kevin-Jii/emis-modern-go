// Package platformauth implements the token protocol owned by the platform service.
package platformauth

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Options struct {
	Issuer             string
	Audience           string
	KeyID              string
	PrivateKeyMaterial string
}

type Manager struct {
	issuer    string
	audience  string
	keyID     string
	private   ed25519.PrivateKey
	public    ed25519.PublicKey
	ephemeral bool
}

type Claims struct {
	jwt.RegisteredClaims
}

type IssuedToken struct {
	Value     string
	SessionID string
	ExpiresAt time.Time
}

func NewManager(options Options) (*Manager, error) {
	issuer := strings.TrimSpace(options.Issuer)
	if issuer == "" {
		issuer = "emis-platform"
	}
	audience := strings.TrimSpace(options.Audience)
	if audience == "" {
		audience = "emis-services"
	}
	keyID := strings.TrimSpace(options.KeyID)
	if keyID == "" {
		keyID = "emis-platform-1"
	}

	private, ephemeral, err := privateKey(options.PrivateKeyMaterial)
	if err != nil {
		return nil, err
	}
	public := private.Public().(ed25519.PublicKey)
	return &Manager{
		issuer: issuer, audience: audience, keyID: keyID,
		private: private, public: public, ephemeral: ephemeral,
	}, nil
}

func privateKey(material string) (ed25519.PrivateKey, bool, error) {
	material = strings.TrimSpace(material)
	if material == "" {
		_, private, err := ed25519.GenerateKey(rand.Reader)
		return private, true, err
	}
	decoded, err := decodeKey(material)
	if err != nil {
		return nil, false, fmt.Errorf("decode auth signing private key: %w", err)
	}
	switch len(decoded) {
	case ed25519.SeedSize:
		return ed25519.NewKeyFromSeed(decoded), false, nil
	case ed25519.PrivateKeySize:
		private := ed25519.PrivateKey(decoded)
		if !bytes.Equal(private, ed25519.NewKeyFromSeed(private.Seed())) {
			return nil, false, errors.New("auth signing private key has an inconsistent public key")
		}
		return private, false, nil
	default:
		return nil, false, fmt.Errorf("auth signing private key must contain %d-byte seed or %d-byte key", ed25519.SeedSize, ed25519.PrivateKeySize)
	}
}

func decodeKey(material string) ([]byte, error) {
	for _, encoding := range []*base64.Encoding{
		base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding,
	} {
		if decoded, err := encoding.DecodeString(material); err == nil {
			return decoded, nil
		}
	}
	return nil, errors.New("key is not valid base64")
}

func (m *Manager) Issue(userID int64, ttl time.Duration) (IssuedToken, error) {
	if m == nil || userID <= 0 || ttl <= 0 {
		return IssuedToken{}, errors.New("invalid token issue request")
	}
	now := time.Now().UTC()
	expiresAt := now.Add(ttl)
	sessionBytes := make([]byte, 24)
	if _, err := rand.Read(sessionBytes); err != nil {
		return IssuedToken{}, err
	}
	sessionID := base64.RawURLEncoding.EncodeToString(sessionBytes)
	claims := Claims{RegisteredClaims: jwt.RegisteredClaims{
		Issuer: m.issuer, Subject: strconv.FormatInt(userID, 10),
		Audience: m.audiences(), ID: sessionID,
		IssuedAt: jwt.NewNumericDate(now), NotBefore: jwt.NewNumericDate(now.Add(-5 * time.Second)),
		ExpiresAt: jwt.NewNumericDate(expiresAt),
	}}
	token := jwt.NewWithClaims(jwt.SigningMethodEdDSA, claims)
	token.Header["kid"] = m.keyID
	value, err := token.SignedString(m.private)
	if err != nil {
		return IssuedToken{}, err
	}
	return IssuedToken{Value: value, SessionID: sessionID, ExpiresAt: expiresAt}, nil
}

// audiences 签发时写入全部服务 aud（aud 按服务区分，2026-12-17），
// 并保留配置的旧 audience 作过渡；业务服务本地验签只认自己那一个。
func (m *Manager) audiences() jwt.ClaimStrings {
	seen := map[string]bool{}
	var result jwt.ClaimStrings
	for _, audience := range []string{m.audience, "emis-platform", "emis-emergency", "emis-firstaid", "emis-aesthetic", "emis-forms"} {
		if audience != "" && !seen[audience] {
			seen[audience] = true
			result = append(result, audience)
		}
	}
	return result
}

func (m *Manager) Parse(value string) (Claims, error) {
	if m == nil {
		return Claims{}, errors.New("token manager is unavailable")
	}
	options := []jwt.ParserOption{
		jwt.WithValidMethods([]string{jwt.SigningMethodEdDSA.Alg()}),
		jwt.WithIssuer(m.issuer), jwt.WithAudience(m.audience),
		jwt.WithExpirationRequired(), jwt.WithIssuedAt(), jwt.WithLeeway(5 * time.Second),
	}
	claims := Claims{}
	token, err := jwt.ParseWithClaims(strings.TrimSpace(value), &claims, func(parsed *jwt.Token) (any, error) {
		if kid, _ := parsed.Header["kid"].(string); kid != m.keyID {
			return nil, errors.New("unknown signing key")
		}
		return m.public, nil
	}, options...)
	if err != nil || !token.Valid || claims.ID == "" || claims.Subject == "" {
		if err == nil {
			err = errors.New("invalid token claims")
		}
		return Claims{}, err
	}
	return claims, nil
}

func (m *Manager) UserID(claims Claims) (int64, error) {
	userID, err := strconv.ParseInt(claims.Subject, 10, 64)
	if err != nil || userID <= 0 {
		return 0, errors.New("invalid token subject")
	}
	return userID, nil
}

func (m *Manager) JWKS() map[string]any {
	return map[string]any{"keys": []map[string]any{{
		"kty": "OKP", "crv": "Ed25519", "use": "sig", "alg": "EdDSA",
		"kid": m.keyID, "x": base64.RawURLEncoding.EncodeToString(m.public),
	}}}
}

func (m *Manager) Issuer() string   { return m.issuer }
func (m *Manager) Audience() string { return m.audience }
func (m *Manager) Ephemeral() bool  { return m != nil && m.ephemeral }
