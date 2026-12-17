package identity

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"
)

// WithMTLS 给 introspection/JWKS 客户端装上客户端证书（服务间
// mTLS，2026-12-17 拍板）。任一路径为空则不启用、保持原样；
// 证书加载失败返回错误，由调用方决定是否启动失败。
func (v *RemoteVerifier) WithMTLS(caFile, certFile, keyFile, serverName string) (*RemoteVerifier, error) {
	if v == nil || strings.TrimSpace(caFile) == "" || strings.TrimSpace(certFile) == "" || strings.TrimSpace(keyFile) == "" {
		return v, nil
	}
	caPEM, err := os.ReadFile(caFile)
	if err != nil {
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, errors.New("mtls ca file contains no certificates")
	}
	certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	transport := &http.Transport{
		TLSClientConfig: &tls.Config{
			MinVersion:   tls.VersionTLS12,
			RootCAs:      pool,
			Certificates: []tls.Certificate{certificate},
			ServerName:   strings.TrimSpace(serverName),
		},
		TLSHandshakeTimeout: 2 * time.Second,
	}
	v.client.Transport = transport
	return v, nil
}
