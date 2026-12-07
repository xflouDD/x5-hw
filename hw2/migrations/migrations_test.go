package migrations_test

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/postgres"
	"github.com/xflouDD/x5-hw/hw2/migrations"
)

func TestInvalidDirection(t *testing.T) {
	require.Error(t, migrations.Apply(context.Background(), nil, "wrong"))
}

func TestMigrations(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	base, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	defer base.Close()
	schema := fmt.Sprintf("migration_%d", time.Now().UnixNano())
	_, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	defer base.ExecContext(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	params := u.Query()
	params.Set("search_path", schema)
	u.RawQuery = params.Encode()
	db, err := postgres.Open(ctx, u.String())
	require.NoError(t, err)
	defer db.Close()

	_, err = db.ExecContext(ctx, "CREATE TABLE order_items (id INT)")
	require.NoError(t, err)
	require.Error(t, migrations.Apply(ctx, db, "up"))
	var exists bool
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('orders') IS NOT NULL").Scan(&exists))
	require.False(t, exists)
	_, err = db.ExecContext(ctx, "DROP TABLE order_items")
	require.NoError(t, err)
	for _, direction := range []string{"up", "up", "down", "down", "up"} {
		require.NoError(t, migrations.Apply(ctx, db, direction))
	}
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('orders') IS NOT NULL").Scan(&exists))
	require.True(t, exists)
	cancelled, stop := context.WithCancel(ctx)
	stop()
	require.Error(t, migrations.Apply(cancelled, db, "up"))
	require.NoError(t, db.Close())
	require.Error(t, migrations.Apply(ctx, db, "up"))
}
