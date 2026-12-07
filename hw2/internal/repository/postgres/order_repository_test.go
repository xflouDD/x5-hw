package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/handler"
	"github.com/xflouDD/x5-hw/hw2/internal/order"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/postgres"
	"github.com/xflouDD/x5-hw/hw2/internal/service"
	"github.com/xflouDD/x5-hw/hw2/migrations"
)

func testDatabase(t *testing.T) (*sql.DB, string) {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	base, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	_, err = base.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, err := base.ExecContext(ctx, "DROP SCHEMA "+schema+" CASCADE")
		require.NoError(t, err)
		require.NoError(t, base.Close())
	})
	u, err := url.Parse(dsn)
	require.NoError(t, err)
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := postgres.Open(ctx, u.String())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, db.Close()) })
	require.NoError(t, migrations.Apply(ctx, db, "up"))
	return db, u.String()
}

func input() order.CreateOrderInput {
	return order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 2, Price: 500000},
		{Name: "Mouse", Quantity: 1, Price: 100000},
	}}
}

func TestPostgresOrderLifecycle(t *testing.T) {
	db, dsn := testDatabase(t)
	ctx := context.Background()
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	empty, err := s.List(ctx)
	require.NoError(t, err)
	require.Empty(t, empty)
	created, err := s.Create(ctx, input())
	require.NoError(t, err)
	require.Equal(t, int64(1100000), created.TotalPrice)
	_, err = s.UpdateStatus(ctx, created.ID, order.StatusProcessing)
	require.NoError(t, err)
	_, err = s.UpdateStatus(ctx, created.ID, order.StatusCompleted)
	require.NoError(t, err)

	otherDB, err := postgres.Open(ctx, dsn)
	require.NoError(t, err)
	defer otherDB.Close()
	other := service.NewOrderService(postgres.NewOrderRepository(otherDB))
	found, err := other.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, created.Items, found.Items)
	require.Equal(t, created.TotalPrice, found.TotalPrice)
	require.Equal(t, order.StatusCompleted, found.Status)
	history, err := other.History(ctx, created.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	require.Equal(t, order.StatusNew, history[0].Status)
	require.Equal(t, order.StatusProcessing, history[1].Status)
	require.Equal(t, order.StatusCompleted, history[2].Status)
	require.False(t, history[1].ChangedAt.Before(history[0].ChangedAt))
	require.False(t, history[2].ChangedAt.Before(history[1].ChangedAt))
	values, err := other.List(ctx)
	require.NoError(t, err)
	require.Len(t, values, 1)
	_, err = other.GetByID(ctx, created.ID+1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = other.UpdateStatus(ctx, created.ID, order.StatusCancelled)
	require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
}

func TestCreateRollback(t *testing.T) {
	for _, badPart := range []string{"item", "history"} {
		t.Run(badPart, func(t *testing.T) {
			db, _ := testDatabase(t)
			now := time.Now()
			value := order.Order{
				Items: input().Items, TotalPrice: 1100000,
				Status: order.StatusNew, CreatedAt: now,
				History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
			}
			if badPart == "item" {
				value.Items[1].Quantity = 0
			} else {
				value.History[0].Status = "wrong"
			}
			_, err := postgres.NewOrderRepository(db).Create(context.Background(), value)
			require.Error(t, err)
			for _, table := range []string{"orders", "order_items", "order_status_history"} {
				var count int
				err := db.QueryRowContext(context.Background(), "SELECT count(*) FROM "+table).Scan(&count)
				require.NoError(t, err)
				require.Zero(t, count)
			}
		})
	}
}

func TestUpdateRollback(t *testing.T) {
	db, _ := testDatabase(t)
	ctx := context.Background()
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	created, err := s.Create(ctx, input())
	require.NoError(t, err)
	_, err = db.ExecContext(ctx,
		"ALTER TABLE order_status_history ADD CONSTRAINT test_reject_processing CHECK (status <> 'processing')")
	require.NoError(t, err)
	_, err = s.UpdateStatus(ctx, created.ID, order.StatusProcessing)
	require.Error(t, err)
	found, err := s.GetByID(ctx, created.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, found.Status)
	require.Len(t, found.History, 1)
}

func TestCancelledContext(t *testing.T) {
	db, _ := testDatabase(t)
	ctx := context.Background()
	repository := postgres.NewOrderRepository(db)
	s := service.NewOrderService(repository)
	created, err := s.Create(ctx, input())
	require.NoError(t, err)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = repository.GetByID(cancelled, created.ID)
	require.True(t, errors.Is(err, context.Canceled))
}

func TestConcurrentStatusUpdates(t *testing.T) {
	tests := []struct {
		name        string
		from        order.Status
		requested   []order.Status
		historySize int
	}{
		{"same transition", order.StatusNew, []order.Status{order.StatusProcessing, order.StatusProcessing}, 2},
		{"competing final statuses", order.StatusProcessing, []order.Status{order.StatusCompleted, order.StatusCancelled}, 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, _ := testDatabase(t)
			s := service.NewOrderService(postgres.NewOrderRepository(db))
			logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
			api := handler.NewRouter(s, logger)
			for round := 0; round < 20; round++ {
				created, err := s.Create(context.Background(), input())
				require.NoError(t, err)
				if tt.from == order.StatusProcessing {
					_, err = s.UpdateStatus(context.Background(), created.ID, order.StatusProcessing)
					require.NoError(t, err)
				}
				start := make(chan struct{})
				results := make(chan int, 2)
				for _, status := range tt.requested {
					go func(status order.Status) {
						<-start
						req := httptest.NewRequest(http.MethodPatch,
							fmt.Sprintf("/api/v1/orders/%d/status", created.ID),
							strings.NewReader(fmt.Sprintf("{\"status\":%q}", status)))
						recorder := httptest.NewRecorder()
						api.ServeHTTP(recorder, req)
						results <- recorder.Code
					}(status)
				}
				close(start)
				codes := []int{<-results, <-results}
				require.ElementsMatch(t, []int{http.StatusOK, http.StatusConflict}, codes)
				value, err := s.GetByID(context.Background(), created.ID)
				require.NoError(t, err)
				require.Len(t, value.History, tt.historySize)
				require.Equal(t, value.Status, value.History[len(value.History)-1].Status)
			}
		})
	}
}

func TestRepositoryErrors(t *testing.T) {
	db, _ := testDatabase(t)
	ctx := context.Background()
	r := postgres.NewOrderRepository(db)
	_, err := r.Update(ctx, 999, func(value order.Order) (order.Order, error) {
		return value, nil
	})
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	require.NoError(t, db.Close())
	_, err = r.Create(ctx, order.Order{})
	require.Error(t, err)
	_, err = r.GetByID(ctx, 1)
	require.Error(t, err)
	_, err = r.List(ctx)
	require.Error(t, err)
	_, err = r.Update(ctx, 1, func(value order.Order) (order.Order, error) {
		return value, nil
	})
	require.Error(t, err)
}

func TestDatabaseTimeout(t *testing.T) {
	tests := []struct {
		name        string
		timeout     time.Duration
		parentEnded bool
	}{
		{"request deadline", 200 * time.Millisecond, true},
		{"repository deadline", 20 * time.Second, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, _ := testDatabase(t)
			s := service.NewOrderService(postgres.NewOrderRepository(db))
			created, err := s.Create(context.Background(), input())
			require.NoError(t, err)

			lock, err := db.BeginTx(context.Background(), nil)
			require.NoError(t, err)
			defer lock.Rollback()
			_, err = lock.ExecContext(context.Background(), "LOCK TABLE orders IN ACCESS EXCLUSIVE MODE")
			require.NoError(t, err)

			ctx, cancel := context.WithTimeout(context.Background(), tt.timeout)
			defer cancel()
			_, err = s.GetByID(ctx, created.ID)
			require.Error(t, err)
			if tt.parentEnded {
				require.ErrorIs(t, ctx.Err(), context.DeadlineExceeded)
			} else {
				require.NoError(t, ctx.Err())
			}

			require.NoError(t, lock.Rollback())
			found, err := s.GetByID(context.Background(), created.ID)
			require.NoError(t, err)
			require.Equal(t, created.ID, found.ID)
		})
	}
}

func TestMigrations(t *testing.T) {
	db, _ := testDatabase(t)
	ctx := context.Background()
	require.NoError(t, migrations.Apply(ctx, db, "up"))
	require.NoError(t, migrations.Apply(ctx, db, "down"))
	require.NoError(t, migrations.Apply(ctx, db, "down"))
	var exists bool
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('orders') IS NOT NULL").Scan(&exists))
	require.False(t, exists)
	require.NoError(t, migrations.Apply(ctx, db, "up"))
	require.NoError(t, db.QueryRowContext(ctx, "SELECT to_regclass('orders') IS NOT NULL").Scan(&exists))
	require.True(t, exists)
	var count int
	require.NoError(t, db.QueryRowContext(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count))
	require.Equal(t, 1, count)
}

func TestAPIWithPostgres(t *testing.T) {
	db, _ := testDatabase(t)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	api := handler.NewRouter(s, logger)
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/orders",
		strings.NewReader(`{"items":[{"name":"Book","quantity":2,"price":100}]}`))
	api.ServeHTTP(recorder, req)
	require.Equal(t, http.StatusCreated, recorder.Code)
	var value order.Order
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &value))
	found, err := s.GetByID(context.Background(), value.ID)
	require.NoError(t, err)
	require.Equal(t, int64(200), found.TotalPrice)
	require.Len(t, found.History, 1)
}
