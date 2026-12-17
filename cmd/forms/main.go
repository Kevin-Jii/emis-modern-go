package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/formsapi"
	"emis-unified-go/internal/formsstore"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/model"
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

	cfg, err := config.LoadForService("forms", 8900)
	if err != nil {
		bootstrapLogger.Error("load forms service config", zap.Error(err))
		return 1
	}
	logger, err := logging.New(cfg.Logging)
	if err != nil {
		bootstrapLogger.Error("initialize forms service logger", zap.Error(err))
		return 1
	}
	defer func() { _ = logging.Sync(logger) }()

	remoteVerifier, err := identity.NewRemoteVerifier(cfg.Auth.IntrospectionURL, cfg.Auth.IntrospectionServiceToken)
	if err == nil {
		remoteVerifier, err = remoteVerifier.WithMTLS(cfg.Auth.MTLSCAFile, cfg.Auth.MTLSCertFile, cfg.Auth.MTLSKeyFile, cfg.Auth.MTLSServerName)
	}
	verifier := remoteVerifier.WithAudience("emis-forms")
	if err != nil {
		logger.Error("initialize platform identity verifier", zap.Error(err))
		return 1
	}
	dataStore, err := formsstore.Open(cfg)
	if err != nil {
		logger.Error("open forms database", zap.Error(err))
		return 1
	}
	defer func() {
		if closeErr := dataStore.Close(); closeErr != nil {
			logger.Error("close forms database", zap.Error(closeErr))
		}
	}()
	errorLogger, err := zap.NewStdLogAt(logger.Named("http_server"), zap.ErrorLevel)
	if err != nil {
		logger.Error("initialize HTTP server error logger", zap.Error(err))
		return 1
	}
	server := &http.Server{
		Addr: cfg.Address(),
		Handler: formsapi.Handler(
			forms.NewService(dataStore),
			verifier,
			func(r *http.Request, user model.User, module, action, detail string) {
				if err := dataStore.WriteAuditLog(r.Context(), user, module, action, r.Method, r.URL.Path, detail, r.RemoteAddr); err != nil {
					logger.Error("write audit log", zap.Error(err), zap.String("module", module), zap.String("action", action))
				}
			},
		),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          errorLogger,
	}
	shutdownSignal, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	serverErrors := make(chan error, 1)
	logger.Info("forms service starting", zap.String("address", cfg.Address()))
	go func() {
		serverErrors <- server.ListenAndServe()
	}()

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("forms service stopped", zap.Error(err))
			return 1
		}
	case <-shutdownSignal.Done():
		logger.Info("forms service shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful HTTP shutdown failed", zap.Error(err))
			return 1
		}
		if err := <-serverErrors; err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("forms service stopped during shutdown", zap.Error(err))
			return 1
		}
	}
	logger.Info("forms service stopped")
	return 0
}
