// Package main（业务模块）提供的能力包括：命令行入口、依赖初始化与进程生命周期管理能力。
//
// 文件名称：main.go
// 功能说明：实现数据库迁移命令入口、参数解析、配置加载和退出码处理。
// Git 用户：Sigma <jeckwell@126.com>
// 记录时间：2026-07-29 03:22:48 +0800
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"
	"go.uber.org/zap"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/logging"
	"emis-unified-go/internal/migration"
)

// main 启动迁移命令运行流程，并把返回值作为进程退出码交给操作系统。
func main() {
	os.Exit(run())
}

// run 校验命令参数，加载配置和日志，建立可响应中断信号的上下文，并统一记录命令失败原因。
func run() int {
	bootstrapLogger, err := zap.NewProduction()
	if err != nil {
		bootstrapLogger = zap.NewNop()
	}
	defer func() { _ = logging.Sync(bootstrapLogger) }()

	if len(os.Args) < 2 {
		usage()
		return 2
	}
	cfg, err := config.Load()
	if err != nil {
		bootstrapLogger.Error("load config", zap.Error(err))
		return 1
	}
	logger, err := logging.New(cfg.Logging)
	if err != nil {
		bootstrapLogger.Error("initialize migration logger", zap.Error(err))
		return 1
	}
	defer func() { _ = logging.Sync(logger) }()

	dir := envOr("GOOSE_MIGRATION_DIR", cfg.MySQL.MigrationDir)
	command := os.Args[1]
	args := os.Args[2:]
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	exitCode, err := runCommand(ctx, cfg, dir, command, args, logger)
	if err != nil {
		fields := []zap.Field{zap.String("command", command), zap.Error(err)}
		if exitCode == 2 {
			logger.Warn("invalid migration command", fields...)
		} else {
			logger.Error("migration command failed", fields...)
		}
	}
	return exitCode
}

// runCommand 分派创建、校验、升级、回滚和状态查询命令；仅需要数据库的命令才建立连接，并区分参数错误与执行错误退出码。
func runCommand(ctx context.Context, cfg config.Config, dir, command string, args []string, logger *zap.Logger) (int, error) {
	if command == "create" {
		if len(args) != 1 {
			return 2, errors.New("usage: go run ./cmd/migrate create NAME")
		}
		if err := migration.Create(dir, args[0]); err != nil {
			return 1, err
		}
		return 0, nil
	}
	if command == "validate" {
		if len(args) != 0 {
			return 2, errors.New("usage: go run ./cmd/migrate validate")
		}
		if err := migration.Validate(ctx, dir); err != nil {
			return 1, err
		}
		fmt.Println("migration files are valid")
		return 0, nil
	}

	dsn := envOr("GOOSE_DBSTRING", cfg.MySQL.DSN)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return 1, fmt.Errorf("open database: %w", err)
	}
	defer func() {
		if closeErr := db.Close(); closeErr != nil {
			logger.Error("close migration database", zap.Error(closeErr))
		}
	}()
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	if cfg.MySQL.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.MySQL.ConnMaxLifetime) * time.Minute)
	}
	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		cancel()
		return 1, fmt.Errorf("connect database: %w", err)
	}
	cancel()

	manager, err := migration.New(db, dir)
	if err != nil {
		return 1, err
	}
	switch command {
	case "up":
		results, err := manager.Up(ctx)
		return commandResult(printResults(results, err))
	case "up-by-one":
		result, err := manager.UpByOne(ctx)
		if err != nil {
			if errors.Is(err, goose.ErrNoNextVersion) {
				fmt.Println("no pending migrations")
				return 0, nil
			}
			return 1, err
		}
		fmt.Println(result)
		return 0, nil
	case "up-to":
		version, err := requiredVersion(command, args)
		if err != nil {
			return 2, err
		}
		results, err := manager.UpTo(ctx, version)
		return commandResult(printResults(results, err))
	case "down":
		result, err := manager.Down(ctx)
		if err != nil {
			return 1, err
		}
		fmt.Println(result)
		return 0, nil
	case "down-to":
		version, err := requiredVersion(command, args)
		if err != nil {
			return 2, err
		}
		results, err := manager.DownTo(ctx, version)
		return commandResult(printResults(results, err))
	case "redo":
		results, err := manager.Redo(ctx)
		return commandResult(printResults(results, err))
	case "status":
		statuses, err := manager.Status(ctx)
		if err != nil {
			return 1, err
		}
		return commandResult(printStatus(statuses))
	case "version":
		current, target, err := manager.Versions(ctx)
		if err != nil {
			return 1, err
		}
		fmt.Printf("current: %d\ntarget:  %d\n", current, target)
		return 0, nil
	default:
		usage()
		return 2, fmt.Errorf("unknown migration command %q", command)
	}
}

// requiredVersion 校验命令仅携带一个非负整数版本号，并返回可供迁移管理器使用的版本值。
func requiredVersion(command string, args []string) (int64, error) {
	if len(args) != 1 {
		return 0, fmt.Errorf("usage: go run ./cmd/migrate %s VERSION", command)
	}
	version, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || version < 0 {
		return 0, fmt.Errorf("invalid migration version %q", args[0])
	}
	return version, nil
}

// printResults 逐项输出迁移结果；没有待执行迁移时给出明确提示，并保留管理器返回的错误。
func printResults(results []*goose.MigrationResult, err error) error {
	for _, result := range results {
		fmt.Println(result)
	}
	if err != nil {
		return err
	}
	if len(results) == 0 {
		fmt.Println("no pending migrations")
	}
	return nil
}

// printStatus 以对齐表格输出版本、状态、应用时间和迁移文件，并返回缓冲区刷新错误。
func printStatus(statuses []*goose.MigrationStatus) error {
	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "VERSION\tSTATE\tAPPLIED AT\tMIGRATION")
	for _, status := range statuses {
		appliedAt := "-"
		if !status.AppliedAt.IsZero() {
			appliedAt = status.AppliedAt.Local().Format(time.DateTime)
		}
		fmt.Fprintf(writer, "%d\t%s\t%s\t%s\n", status.Source.Version, status.State, appliedAt, status.Source.Path)
	}
	return writer.Flush()
}

// commandResult 将迁移执行错误统一映射为退出码 1，成功映射为退出码 0。
func commandResult(err error) (int, error) {
	if err != nil {
		return 1, err
	}
	return 0, nil
}

// envOr 优先读取非空环境变量，未配置时返回调用方提供的默认值。
func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

// usage 向标准错误输出迁移命令、参数格式和各子命令用途。
func usage() {
	fmt.Fprintln(os.Stderr, `Usage: go run ./cmd/migrate COMMAND [ARGS]

Commands:
  up                  apply all pending migrations
  up-by-one           apply the next pending migration
  up-to VERSION       apply pending migrations through VERSION
  down                roll back the latest reversible migration
  down-to VERSION     roll back reversible migrations above VERSION
  redo                roll back and re-apply the latest migration
  status              show all migration states
  version             show current and target versions
  validate            validate all adapted SQL migrations
  create NAME         create the next sequential SQL migration`)
}
