package servicehost

import (
	"errors"
	"net/http"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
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
	handler := httpapi.NewWithProfile(cfg, dataStore, adapters, logger.Named("http"), profile, verifier)
	if profile == httpapi.ProfilePlatform {
		mtlsServer, mtlsListener, mtlsErr := httpapi.MTLSListener(cfg, handler)
		if mtlsErr != nil {
			logger.Error("initialize mtls listener", zap.Error(mtlsErr))
			return 1
		}
		if mtlsServer != nil {
			logger.Info("mtls service starting", zap.String("address", cfg.Auth.MTLSListen))
			go func() {
				if err := mtlsServer.Serve(mtlsListener); err != nil && !errors.Is(err, http.ErrServerClosed) {
					logger.Error("mtls service stopped", zap.Error(err))
				}
			}()
			defer func() { _ = mtlsServer.Close() }()
		}
	}
	server := &http.Server{Addr: cfg.Address(), Handler: handler, ReadHeaderTimeout: 10 * time.Second}
	logger.Info("service starting", zap.String("service", serviceName), zap.String("address", cfg.Address()))
	if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("service stopped", zap.Error(err))
		return 1
	}
	return 0
}
