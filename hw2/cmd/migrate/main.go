package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"time"

	"github.com/xflouDD/x5-hw/hw2/internal/repository/postgres"
	"github.com/xflouDD/x5-hw/hw2/migrations"
)

func main() {
	if err := run(os.Args[1:], os.Getenv("DATABASE_URL")); err != nil {
		slog.Error("migration failed", "error", err)
		os.Exit(1)
	}
	slog.Info("migration completed", "direction", os.Args[1])
}

func run(args []string, url string) error {
	if len(args) != 1 || (args[0] != "up" && args[0] != "down") {
		return errors.New("usage: go run ./cmd/migrate up|down")
	}
	if url == "" {
		return errors.New("DATABASE_URL is required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, url)
	if err != nil {
		return err
	}
	defer db.Close()
	return migrations.Apply(ctx, db, args[0])
}
