package httpapi

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"emis-unified-go/internal/config"
)

// MTLSListener 为 platform 开服务间 mTLS 端口：只接受持内部 CA
// 客户端证书的连接，handler 与主端口相同（业务服务只调
// introspection/JWKS）。配置不齐时返回 nil, nil 表示不启用。
func MTLSListener(cfg config.Config, handler http.Handler) (*http.Server, net.Listener, error) {
	auth := cfg.Auth
	if strings.TrimSpace(auth.MTLSListen) == "" || strings.TrimSpace(auth.MTLSCAFile) == "" ||
		strings.TrimSpace(auth.MTLSCertFile) == "" || strings.TrimSpace(auth.MTLSKeyFile) == "" {
		return nil, nil, nil
	}
	caPEM, err := os.ReadFile(auth.MTLSCAFile)
	if err != nil {
		return nil, nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		return nil, nil, errors.New("mtls ca file contains no certificates")
	}
	certificate, err := tls.LoadX509KeyPair(auth.MTLSCertFile, auth.MTLSKeyFile)
	if err != nil {
		return nil, nil, err
	}
	tlsConfig := &tls.Config{
		MinVersion:   tls.VersionTLS12,
		Certificates: []tls.Certificate{certificate},
		ClientAuth:   tls.RequireAndVerifyClientCert,
		ClientCAs:    pool,
	}
	listener, err := tls.Listen("tcp", auth.MTLSListen, tlsConfig)
	if err != nil {
		return nil, nil, err
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	return server, listener, nil
}
