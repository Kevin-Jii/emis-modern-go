package main

import (
	"errors"
	"net/http"
	"os"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/aesthetic"
	"emis-unified-go/internal/aestheticapi"
	"emis-unified-go/internal/config"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/logging"
)

func main() {
	os.Exit(run())
}

func run() int {
	bootstrapLogger, err := zap.NewProduction()
	if err != nil {
		bootstrapLogger = zap.NewNop()
	}
	defer func() { _ = logging.Sync(bootstrapLogger) }()

	cfg, err := config.LoadForService("aesthetic", 8924)
	if err != nil {
		bootstrapLogger.Error("load aesthetic service config", zap.Error(err))
		return 1
	}
	logger, err := logging.New(cfg.Logging)
	if err != nil {
		bootstrapLogger.Error("initialize aesthetic service logger", zap.Error(err))
		return 1
	}
	defer func() { _ = logging.Sync(logger) }()

	verifier, err := identity.NewRemoteVerifier(cfg.Auth.IntrospectionURL, cfg.Auth.IntrospectionServiceToken)
	if err != nil {
		logger.Error("initialize platform identity verifier", zap.Error(err))
		return 1
	}
	errorLogger, err := zap.NewStdLogAt(logger.Named("http_server"), zap.ErrorLevel)
	if err != nil {
		logger.Error("initialize HTTP server error logger", zap.Error(err))
		return 1
	}
	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           aestheticapi.New(aesthetic.NewService(), verifier),
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          errorLogger,
	}
	logger.Info("aesthetic service starting", zap.String("address", cfg.Address()))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("aesthetic service stopped", zap.Error(err))
		return 1
	}
	return 0
}
