package service_test

import (
	"context"
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/order"
	"github.com/xflouDD/x5-hw/hw2/internal/service"
)

type fakeRepository struct {
	items  []order.Order
	nextID int64
}

func newFakeRepository() *fakeRepository {
	return &fakeRepository{items: make([]order.Order, 0), nextID: 1}
}

func (r *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	value.ID = r.nextID
	r.nextID++
	r.items = append(r.items, value)
	return value, nil
}

func (r *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	for _, value := range r.items {
		if value.ID == id {
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (r *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	return append([]order.Order(nil), r.items...), nil
}

func (r *fakeRepository) Update(_ context.Context, id int64, change func(order.Order) (order.Order, error)) (order.Order, error) {
	for i := range r.items {
		if r.items[i].ID == id {
			value, err := change(r.items[i])
			if err != nil {
				return order.Order{}, err
			}
			r.items[i] = value
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func validInput() order.CreateOrderInput {
	return order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 2, Price: 500_00},
		{Name: "Mouse", Quantity: 1, Price: 250_00},
	}}
}

func TestCreateSuccess(t *testing.T) {
	t.Parallel()

	orderService := service.NewOrderService(newFakeRepository())
	created, err := orderService.Create(context.Background(), validInput())

	require.NoError(t, err)
	assert.Equal(t, int64(1), created.ID)
	assert.Equal(t, int64(125_000), created.TotalPrice)
	assert.Equal(t, order.StatusNew, created.Status)
	assert.False(t, created.CreatedAt.IsZero())
	require.Len(t, created.History, 1)
	assert.Equal(t, order.StatusNew, created.History[0].Status)
	assert.Equal(t, created.CreatedAt, created.History[0].ChangedAt)
}

func TestCreateValidation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		input order.CreateOrderInput
	}{
		{name: "no items", input: order.CreateOrderInput{}},
		{name: "empty name", input: order.CreateOrderInput{Items: []order.Item{{Name: "", Quantity: 1, Price: 100}}}},
		{name: "blank name", input: order.CreateOrderInput{Items: []order.Item{{Name: "   ", Quantity: 1, Price: 100}}}},
		{name: "zero quantity", input: order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 0, Price: 100}}}},
		{name: "negative quantity", input: order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: -1, Price: 100}}}},
		{name: "zero price", input: order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 1, Price: 0}}}},
		{name: "negative price", input: order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 1, Price: -100}}}},
		{name: "multiplication overflow", input: order.CreateOrderInput{Items: []order.Item{{Name: "Book", Quantity: 1000000, Price: math.MaxInt64}}}},
		{name: "addition overflow", input: order.CreateOrderInput{Items: []order.Item{
			{Name: "Book", Quantity: 1, Price: math.MaxInt64},
			{Name: "Pen", Quantity: 1, Price: 1},
		}}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			orderService := service.NewOrderService(newFakeRepository())

			_, err := orderService.Create(context.Background(), tt.input)

			assert.ErrorIs(t, err, order.ErrInvalidOrder)
		})
	}
}

func TestCreateAtInt64Limit(t *testing.T) {
	s := service.NewOrderService(newFakeRepository())
	value, err := s.Create(context.Background(), order.CreateOrderInput{
		Items: []order.Item{{Name: "Limit", Quantity: 1, Price: math.MaxInt64}},
	})
	require.NoError(t, err)
	require.Equal(t, int64(math.MaxInt64), value.TotalPrice)
}

func TestGetByIDAndList(t *testing.T) {
	t.Parallel()

	orderService := service.NewOrderService(newFakeRepository())
	first, err := orderService.Create(context.Background(), validInput())
	require.NoError(t, err)
	second, err := orderService.Create(context.Background(), order.CreateOrderInput{Items: []order.Item{
		{Name: "Monitor", Quantity: 1, Price: 300_000},
	}})
	require.NoError(t, err)

	found, err := orderService.GetByID(context.Background(), first.ID)
	require.NoError(t, err)
	assert.Equal(t, first, found)

	_, err = orderService.GetByID(context.Background(), 999)
	assert.ErrorIs(t, err, order.ErrOrderNotFound)

	values, err := orderService.List(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []order.Order{first, second}, values)
}

func TestAllowedStatusTransitions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		preStatus order.Status
		newStatus order.Status
	}{
		{name: "new to processing", preStatus: order.StatusNew, newStatus: order.StatusProcessing},
		{name: "new to cancelled", preStatus: order.StatusNew, newStatus: order.StatusCancelled},
		{name: "processing to completed", preStatus: order.StatusProcessing, newStatus: order.StatusCompleted},
		{name: "processing to cancelled", preStatus: order.StatusProcessing, newStatus: order.StatusCancelled},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			orderService := service.NewOrderService(newFakeRepository())
			created, err := orderService.Create(context.Background(), validInput())
			require.NoError(t, err)
			if tt.preStatus == order.StatusProcessing {
				_, err = orderService.UpdateStatus(context.Background(), created.ID, order.StatusProcessing)
				require.NoError(t, err)
			}

			updated, err := orderService.UpdateStatus(context.Background(), created.ID, tt.newStatus)

			require.NoError(t, err)
			assert.Equal(t, tt.newStatus, updated.Status)
			assert.Equal(t, tt.newStatus, updated.History[len(updated.History)-1].Status)
		})
	}
}

func TestRejectedStatusTransitions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		statuses  []order.Status
		requested order.Status
	}{
		{name: "new to completed", statuses: []order.Status{order.StatusNew}, requested: order.StatusCompleted},
		{name: "new to new", statuses: []order.Status{order.StatusNew}, requested: order.StatusNew},
		{name: "processing to new", statuses: []order.Status{order.StatusNew, order.StatusProcessing}, requested: order.StatusNew},
		{name: "completed is final", statuses: []order.Status{order.StatusNew, order.StatusProcessing, order.StatusCompleted}, requested: order.StatusCancelled},
		{name: "cancelled is final", statuses: []order.Status{order.StatusNew, order.StatusCancelled}, requested: order.StatusProcessing},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			orderService := service.NewOrderService(newFakeRepository())
			created, err := orderService.Create(context.Background(), validInput())
			require.NoError(t, err)
			for _, status := range tt.statuses[1:] {
				_, err = orderService.UpdateStatus(context.Background(), created.ID, status)
				require.NoError(t, err)
			}

			_, err = orderService.UpdateStatus(context.Background(), created.ID, tt.requested)

			assert.ErrorIs(t, err, order.ErrInvalidStatusTransition)
		})
	}
}

func TestHistory(t *testing.T) {
	t.Parallel()

	orderService := service.NewOrderService(newFakeRepository())
	created, err := orderService.Create(context.Background(), validInput())
	require.NoError(t, err)
	_, err = orderService.UpdateStatus(context.Background(), created.ID, order.StatusProcessing)
	require.NoError(t, err)
	_, err = orderService.UpdateStatus(context.Background(), created.ID, order.StatusCompleted)
	require.NoError(t, err)

	history, err := orderService.History(context.Background(), created.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	assert.Equal(t, []order.Status{order.StatusNew, order.StatusProcessing, order.StatusCompleted}, []order.Status{
		history[0].Status,
		history[1].Status,
		history[2].Status,
	})
	assert.False(t, history[1].ChangedAt.Before(history[0].ChangedAt))
	assert.False(t, history[2].ChangedAt.Before(history[1].ChangedAt))
}
