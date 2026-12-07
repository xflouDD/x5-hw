package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/postgres"
)

func TestRunValidation(t *testing.T) {
	for _, args := range [][]string{nil, {"unknown"}, {"up", "down"}} {
		require.Error(t, run(args, ""))
	}
	require.ErrorContains(t, run([]string{"up"}, ""), "DATABASE_URL is required")
	require.Error(t, run([]string{"up"}, "%"))
}

func TestRunMigrations(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	defer db.Close()
	schema := fmt.Sprintf("cli_%d", time.Now().UnixNano())
	_, err = db.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer db.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	params := u.Query()
	params.Set("search_path", schema)
	u.RawQuery = params.Encode()
	for _, direction := range []string{"up", "up", "down", "down"} {
		require.NoError(t, run([]string{direction}, u.String()))
	}
}
