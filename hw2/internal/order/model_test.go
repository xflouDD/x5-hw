package order_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/xflouDD/x5-hw/hw2/internal/order"
)

func TestOrderJSON(t *testing.T) {
	now := time.Now()
	value := order.Order{
		ID: 1, Items: []order.Item{{Name: "Book", Quantity: 2, Price: 100}},
		TotalPrice: 200, Status: order.StatusNew, CreatedAt: now,
		History: []order.StatusChange{{Status: order.StatusNew, ChangedAt: now}},
	}
	data, err := json.Marshal(value)
	require.NoError(t, err)
	var fields map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(data, &fields))
	require.NotContains(t, fields, "history")
	var decoded order.Order
	require.NoError(t, json.Unmarshal(data, &decoded))
	require.Equal(t, value.Items, decoded.Items)
	require.Equal(t, value.TotalPrice, decoded.TotalPrice)
	require.Equal(t, value.Status, decoded.Status)
	require.True(t, value.CreatedAt.Equal(decoded.CreatedAt))
}
