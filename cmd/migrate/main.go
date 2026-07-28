package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"emis-unified-go/internal/config"
	"emis-unified-go/internal/migration"
)

func main() {
	log.SetFlags(0)
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}
	dir := envOr("GOOSE_MIGRATION_DIR", cfg.MySQL.MigrationDir)
	command := os.Args[1]
	args := os.Args[2:]
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if command == "create" {
		if len(args) != 1 {
			log.Fatal("usage: go run ./cmd/migrate create NAME")
		}
		if err := migration.Create(dir, args[0]); err != nil {
			log.Fatal(err)
		}
		return
	}
	if command == "validate" {
		if len(args) != 0 {
			log.Fatal("usage: go run ./cmd/migrate validate")
		}
		if err := migration.Validate(ctx, dir); err != nil {
			log.Fatal(err)
		}
		fmt.Println("migration files are valid")
		return
	}

	dsn := envOr("GOOSE_DBSTRING", cfg.MySQL.DSN)
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		log.Fatalf("open database: %v", err)
	}
	defer db.Close()
	db.SetMaxOpenConns(cfg.MySQL.MaxOpenConns)
	db.SetMaxIdleConns(cfg.MySQL.MaxIdleConns)
	if cfg.MySQL.ConnMaxLifetime > 0 {
		db.SetConnMaxLifetime(time.Duration(cfg.MySQL.ConnMaxLifetime) * time.Minute)
	}
	pingCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := db.PingContext(pingCtx); err != nil {
		cancel()
		log.Fatalf("connect database: %v", err)
	}
	cancel()

	manager, err := migration.New(db, dir)
	if err != nil {
		log.Fatal(err)
	}
	switch command {
	case "up":
		results, err := manager.Up(ctx)
		printResults(results, err)
	case "up-by-one":
		result, err := manager.UpByOne(ctx)
		if err != nil {
			if errors.Is(err, goose.ErrNoNextVersion) {
				fmt.Println("no pending migrations")
				return
			}
			log.Fatal(err)
		}
		fmt.Println(result)
	case "up-to":
		version := requiredVersion(command, args)
		results, err := manager.UpTo(ctx, version)
		printResults(results, err)
	case "down":
		result, err := manager.Down(ctx)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println(result)
	case "down-to":
		version := requiredVersion(command, args)
		results, err := manager.DownTo(ctx, version)
		printResults(results, err)
	case "redo":
		results, err := manager.Redo(ctx)
		printResults(results, err)
	case "status":
		statuses, err := manager.Status(ctx)
		if err != nil {
			log.Fatal(err)
		}
		printStatus(statuses)
	case "version":
		current, target, err := manager.Versions(ctx)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("current: %d\ntarget:  %d\n", current, target)
	default:
		usage()
		os.Exit(2)
	}
}

func requiredVersion(command string, args []string) int64 {
	if len(args) != 1 {
		log.Fatalf("usage: go run ./cmd/migrate %s VERSION", command)
	}
	version, err := strconv.ParseInt(args[0], 10, 64)
	if err != nil || version < 0 {
		log.Fatalf("invalid migration version %q", args[0])
	}
	return version
}

func printResults(results []*goose.MigrationResult, err error) {
	for _, result := range results {
		fmt.Println(result)
	}
	if err != nil {
		log.Fatal(err)
	}
	if len(results) == 0 {
		fmt.Println("no pending migrations")
	}
}

func printStatus(statuses []*goose.MigrationStatus) {
	writer := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(writer, "VERSION\tSTATE\tAPPLIED AT\tMIGRATION")
	for _, status := range statuses {
		appliedAt := "-"
		if !status.AppliedAt.IsZero() {
			appliedAt = status.AppliedAt.Local().Format(time.DateTime)
		}
		fmt.Fprintf(writer, "%d\t%s\t%s\t%s\n", status.Source.Version, status.State, appliedAt, status.Source.Path)
	}
	if err := writer.Flush(); err != nil {
		log.Fatal(err)
	}
}

func envOr(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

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
