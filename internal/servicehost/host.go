package servicehost

import (
	"context"
	"errors"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/formsstore"
	"emis-unified-go/internal/httpapi"
	"emis-unified-go/internal/identity"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/store"
)

func Run(profile httpapi.Profile, serviceName string, defaultPort int) int {
	bootstrapLogger, err := zap.NewProduction()
	if err != nil {
		bootstrapLogger = zap.NewNop()
	}
	defer func() { _ = logging.Sync(bootstrapLogger) }()
	cfg, err := config.LoadForService(serviceName, defaultPort)
	if err != nil {
		bootstrapLogger.Error("load service config", zap.Error(err))
		return 1
	}
	logger, err := logging.New(cfg.Logging)
	if err != nil {
		bootstrapLogger.Error("initialize service logger", zap.Error(err))
		return 1
	}
	defer func() { _ = logging.Sync(logger) }()

	var dataStore *store.Store
	if profile == httpapi.ProfilePlatform {
		dataStore, err = store.Open(cfg)
	} else {
		dataStore, err = store.OpenBusiness(cfg)
	}
	if err != nil {
		logger.Error("open service data store", zap.Error(err))
		return 1
	}
	defer func() { _ = dataStore.Close() }()

	adapters := integration.NewDisabledAdapters()
	if cfg.Integrations.Print.Enabled {
		if printer, printerErr := integration.NewChromePrintService(cfg.Integrations.Print.ChromePath, time.Duration(cfg.Integrations.Print.TimeoutSeconds)*time.Second); printerErr == nil {
			adapters.Print = printer
		} else {
			logger.Warn("document PDF renderer unavailable", zap.Error(printerErr))
		}
	}
	var verifier identity.Verifier
	if profile != httpapi.ProfilePlatform {
		var remote *identity.RemoteVerifier
		remote, err = identity.NewRemoteVerifier(cfg.Auth.IntrospectionURL, cfg.Auth.IntrospectionServiceToken)
		if err == nil {
			remote, err = remote.WithMTLS(cfg.Auth.MTLSCAFile, cfg.Auth.MTLSCertFile, cfg.Auth.MTLSKeyFile, cfg.Auth.MTLSServerName)
		}
		if err == nil {
			verifier = remote.WithAudience("emis-" + serviceName)
		}
		if err != nil {
			logger.Error("initialize platform identity verifier", zap.Error(err))
			return 1
		}
	}
	// 动态表单平台化：platform 直服动态表单，独立库 emis_forms。
	// 打开失败只降级动态表单接口（500），不拖垮平台进程。
	var formsService *forms.Service
	if profile == httpapi.ProfilePlatform {
		formsStore, formsErr := formsstore.Open(cfg)
		if formsErr != nil {
			logger.Error("open forms database; dynamic form routes degraded", zap.Error(formsErr))
		} else {
			defer func() { _ = formsStore.Close() }()
			formsService = forms.NewService(formsStore)
		}
	}
	handler := httpapi.NewWithProfileAndForms(cfg, dataStore, adapters, logger.Named("http"), profile, verifier, formsService)
	var mtlsServer *http.Server
	var mtlsListener net.Listener
	if profile == httpapi.ProfilePlatform {
		var mtlsErr error
		mtlsServer, mtlsListener, mtlsErr = httpapi.MTLSListener(cfg, handler)
		if mtlsErr != nil {
			logger.Error("initialize mtls listener", zap.Error(mtlsErr))
			return 1
		}
	}
	errorLogger, err := zap.NewStdLogAt(logger.Named("http_server"), zap.ErrorLevel)
	if err != nil {
		logger.Error("initialize HTTP server error logger", zap.Error(err))
		return 1
	}
	server := &http.Server{
		Addr:              cfg.Address(),
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
		ErrorLog:          errorLogger,
	}
	shutdownSignal, stopSignals := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSignals()
	serverErrors := make(chan error, 2)
	if mtlsServer != nil {
		logger.Info("mtls service starting", zap.String("address", cfg.Auth.MTLSListen))
		go func() { serverErrors <- mtlsServer.Serve(mtlsListener) }()
	}
	logger.Info("service starting", zap.String("service", serviceName), zap.String("address", cfg.Address()))
	go func() { serverErrors <- server.ListenAndServe() }()

	select {
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("service stopped", zap.Error(err))
			return 1
		}
	case <-shutdownSignal.Done():
		logger.Info("service shutting down", zap.String("service", serviceName))
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if mtlsServer != nil {
			if err := mtlsServer.Shutdown(shutdownCtx); err != nil {
				logger.Error("graceful mtls shutdown failed", zap.Error(err))
				_ = mtlsServer.Close()
			}
		}
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful HTTP shutdown failed", zap.Error(err))
			return 1
		}
	}
	logger.Info("service stopped", zap.String("service", serviceName))
	return 0
}
