// Package main（业务模块）提供的能力包括：命令行入口、依赖初始化与进程生命周期管理能力。
//
// 文件名称：main.go
// 功能说明：实现 HTTP 服务入口、配置加载、日志初始化、依赖装配和进程退出处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package main

import (
	"errors"
	"net/http"
	"os"
	"time"

	"go.uber.org/zap"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/forms"
	"emis-unified-go/internal/formsstore"
	"emis-unified-go/internal/httpapi"
	"emis-unified-go/internal/integration"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/store"
)

// main 启动服务运行流程，并把返回值作为进程退出码交给操作系统。
func main() {
	os.Exit(run())
}

// run 加载配置和结构化日志，初始化数据库与外部适配器，装配 HTTP 服务，并把启动失败转换为非零退出码。
func run() int {
	bootstrapLogger, err := zap.NewProduction()
	if err != nil {
		bootstrapLogger = zap.NewNop()
	}
	defer func() { _ = logging.Sync(bootstrapLogger) }()

	cfg, err := config.Load()
	if err != nil {
		bootstrapLogger.Error("load config", zap.Error(err))
		return 1
	}
	logger, err := logging.New(cfg.Logging)
	if err != nil {
		bootstrapLogger.Error("initialize application logger", zap.Error(err))
		return 1
	}
	defer func() { _ = logging.Sync(logger) }()

	dataStore, err := store.Open(cfg)
	if err != nil {
		logger.Error("open data store", zap.Error(err))
		return 1
	}
	defer func() {
		if closeErr := dataStore.Close(); closeErr != nil {
			logger.Error("close data store", zap.Error(closeErr))
		}
	}()

	adapters := integration.NewDisabledAdapters()
	if cfg.Integrations.Print.Enabled {
		printService, printErr := integration.NewChromePrintService(
			cfg.Integrations.Print.ChromePath,
			time.Duration(cfg.Integrations.Print.TimeoutSeconds)*time.Second,
		)
		if printErr != nil {
			logger.Warn("document PDF renderer unavailable", zap.Error(printErr))
		} else {
			adapters.Print = printService
			logger.Info("document PDF renderer enabled")
		}
	}

	// 动态表单平台化：统一进程直服动态表单，独立库 emis_forms；
	// 打开失败只降级动态表单接口，不拖垮进程。
	var formsService *forms.Service
	if formsStore, formsErr := formsstore.Open(cfg); formsErr != nil {
		logger.Error("open forms database; dynamic form routes degraded", zap.Error(formsErr))
	} else {
		defer func() { _ = formsStore.Close() }()
		formsService = forms.NewService(formsStore)
	}

	logger.Info("manager API starting",
		zap.String("address", cfg.Address()),
		zap.String("swagger_url", "http://"+cfg.Address()+"/swagger/"),
		zap.String("openapi_url", "http://"+cfg.Address()+"/docs/openapi.yaml"),
	)
	serverErrorLog, err := zap.NewStdLogAt(logger.Named("http_server"), zap.ErrorLevel)
	if err != nil {
		logger.Error("initialize HTTP server error logger", zap.Error(err))
		return 1
	}
	httpServer := &http.Server{
		Addr:     cfg.Address(),
		Handler:  httpapi.NewWithAdaptersAndLoggerAndForms(cfg, dataStore, adapters, logger.Named("http"), formsService),
		ErrorLog: serverErrorLog,
	}
	if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("HTTP server stopped", zap.Error(err))
		return 1
	}
	return 0
}
