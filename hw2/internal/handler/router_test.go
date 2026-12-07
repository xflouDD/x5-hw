package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	_ "github.com/xflouDD/x5-hw/hw2/docs"
	"github.com/xflouDD/x5-hw/hw2/internal/order"
	"github.com/xflouDD/x5-hw/hw2/internal/repository/memory"
	"github.com/xflouDD/x5-hw/hw2/internal/service"
)

func testAPI() http.Handler {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	return NewRouter(service.NewOrderService(memory.NewOrderRepository()), logger)
}

func request(api http.Handler, method, path, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	api.ServeHTTP(recorder, req)
	return recorder
}

func TestOrderAPI(t *testing.T) {
	api := testAPI()
	created := request(api, "POST", "/api/v1/orders",
		`{"items":[{"name":"Keyboard","quantity":2,"price":500000}]}`)
	require.Equal(t, http.StatusCreated, created.Code)
	require.NotEmpty(t, created.Header().Get("X-Request-ID"))
	var value order.Order
	require.NoError(t, json.Unmarshal(created.Body.Bytes(), &value))
	require.Positive(t, value.ID)
	require.Equal(t, int64(1000000), value.TotalPrice)
	require.Equal(t, order.StatusNew, value.Status)
	path := fmt.Sprintf("/api/v1/orders/%d", value.ID)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"health", "GET", "/health", ""},
		{"list", "GET", "/api/v1/orders", ""},
		{"get", "GET", path, ""},
		{"status", "PATCH", path + "/status", `{"status":"processing"}`},
		{"history", "GET", path + "/history", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			response := request(api, tt.method, tt.path, tt.body)
			require.Equal(t, http.StatusOK, response.Code)
			require.Equal(t, "application/json", response.Header().Get("Content-Type"))
			require.True(t, json.Valid(response.Body.Bytes()))
			switch tt.name {
			case "health":
				require.JSONEq(t, `{"status":"ok"}`, response.Body.String())
			case "list":
				var values []order.Order
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &values))
				require.Len(t, values, 1)
				require.Equal(t, value.ID, values[0].ID)
			case "get":
				var found order.Order
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &found))
				require.Equal(t, value.ID, found.ID)
				require.Equal(t, value.Items, found.Items)
			case "status":
				var updated order.Order
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &updated))
				require.Equal(t, order.StatusProcessing, updated.Status)
			case "history":
				var history []order.StatusChange
				require.NoError(t, json.Unmarshal(response.Body.Bytes(), &history))
				require.Len(t, history, 2)
				require.Equal(t, order.StatusNew, history[0].Status)
				require.Equal(t, order.StatusProcessing, history[1].Status)
			}
		})
	}
}

func TestAPIErrors(t *testing.T) {
	tests := []struct {
		name   string
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"bad JSON", "POST", "/api/v1/orders", "{", 400, "INVALID_JSON"},
		{"trailing JSON", "POST", "/api/v1/orders", "{} {}", 400, "INVALID_JSON"},
		{"empty order", "POST", "/api/v1/orders", `{"items":[]}`, 400, "INVALID_ORDER"},
		{"price overflow", "POST", "/api/v1/orders", `{"items":[{"name":"Book","quantity":1000000,"price":9223372036854775807}]}`, 400, "INVALID_ORDER"},
		{"bad ID", "GET", "/api/v1/orders/abc", "", 400, "INVALID_ORDER_ID"},
		{"missing order", "GET", "/api/v1/orders/999", "", 404, "ORDER_NOT_FOUND"},
		{"missing history", "GET", "/api/v1/orders/999/history", "", 404, "ORDER_NOT_FOUND"},
		{"missing status", "PATCH", "/api/v1/orders/999/status", `{"status":"processing"}`, 404, "ORDER_NOT_FOUND"},
		{"unknown status", "PATCH", "/api/v1/orders/1/status", `{"status":"wrong"}`, 400, "INVALID_STATUS"},
		{"forbidden transition", "PATCH", "/api/v1/orders/1/status", `{"status":"completed"}`, 409, "INVALID_STATUS_TRANSITION"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			api := testAPI()
			created := request(api, "POST", "/api/v1/orders",
				`{"items":[{"name":"Book","quantity":1,"price":100}]}`)
			require.Equal(t, http.StatusCreated, created.Code)
			response := request(api, tt.method, tt.path, tt.body)
			require.Equal(t, tt.status, response.Code)
			var body ErrorResponse
			require.NoError(t, json.Unmarshal(response.Body.Bytes(), &body))
			require.Equal(t, tt.code, body.Code)
		})
	}
}

func TestEmptyListAndSwagger(t *testing.T) {
	api := testAPI()
	response := request(api, "GET", "/api/v1/orders", "")
	require.Equal(t, http.StatusOK, response.Code)
	require.JSONEq(t, "[]", response.Body.String())
	for _, path := range []string{"/swagger/index.html", "/swagger/doc.json"} {
		require.Equal(t, http.StatusOK, request(api, "GET", path, "").Code)
	}
}

func TestInternalErrorAndRecovery(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	h := &Handler{logger: logger}
	response := httptest.NewRecorder()
	h.writeError(response, errors.New("private database details"))
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, response.Body.String())

	api := requestLoggingMiddleware(logger)(recoveryMiddleware(logger)(http.HandlerFunc(
		func(http.ResponseWriter, *http.Request) {
			panic("private panic details")
		},
	)))
	response = request(api, "GET", "/", "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, response.Body.String())
}
