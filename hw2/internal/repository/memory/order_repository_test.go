package memory_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/order"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/memory"
)

func TestRepository(t *testing.T) {
	ctx := context.Background()
	r := memory.NewOrderRepository()
	values, err := r.List(ctx)
	require.NoError(t, err)
	require.Empty(t, values)
	now := time.Now()
	input := order.Order{
		Items:      []order.Item{{Name: "Book", Quantity: 1, Price: 100}},
		TotalPrice: 100, Status: order.StatusNew, CreatedAt: now,
		History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}
	first, err := r.Create(ctx, input)
	require.NoError(t, err)
	second, err := r.Create(ctx, input)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.ID)
	values, err = r.List(ctx)
	require.NoError(t, err)
	require.Equal(t, []order.Order{first, second}, values)

	input.Items[0].Name = "changed"
	first.Items[0].Name = "changed"
	values[0].History[0].Status = order.StatusCancelled
	found, err := r.GetByID(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, "Book", found.Items[0].Name)
	require.Equal(t, order.StatusNew, found.History[0].Status)
	updated, err := r.Update(ctx, first.ID, func(value order.Order) (order.Order, error) {
		value.Status = order.StatusProcessing
		value.History = append(value.History, order.StatusChange{Status: order.StatusProcessing, ChangedAt: time.Now()})
		return value, nil
	})
	require.NoError(t, err)
	require.Equal(t, order.StatusProcessing, updated.Status)
	updated.Items[0].Name = "changed again"
	stored, err := r.GetByID(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, "Book", stored.Items[0].Name)

	failure := errors.New("change failed")
	_, err = r.Update(ctx, first.ID, func(value order.Order) (order.Order, error) {
		value.Items[0].Name = "must not be saved"
		return order.Order{}, failure
	})
	require.ErrorIs(t, err, failure)
	unchanged, err := r.GetByID(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, stored, unchanged)
	_, err = r.GetByID(ctx, 999)
	require.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = r.Update(ctx, 999, func(value order.Order) (order.Order, error) { return value, nil })
	require.ErrorIs(t, err, order.ErrOrderNotFound)
}
