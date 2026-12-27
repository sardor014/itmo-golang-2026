package handler_test

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func testRouter(t *testing.T, service handler.OrderService, logger *slog.Logger) (http.Handler, string) {
	t.Helper()
	auth, err := handler.NewAuth(strings.Repeat("a", 32), "alice:demo")
	require.NoError(t, err)
	gateway := handler.Gateway{Auth: auth}
	router := gateway.Router(service, logger)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"username":"alice","password":"demo"}`)))
	require.Equal(t, 200, w.Code)
	var result map[string]string
	require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
	return router, "Bearer " + result["access_token"]
}

func TestOrdersAPI(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	router, token := testRouter(t, service.NewOrderService(memory.NewOrderRepository()), logger)
	const path = "/api/v1/orders"
	tests := []struct {
		method string
		path   string
		body   string
		status int
		code   string
	}{
		{"GET", "/health", "", 200, ""},
		{"GET", path, "", 200, ""},
		{"POST", path, "{", 400, "INVALID_JSON"},
		{"POST", path, "{} {}", 400, "INVALID_JSON"},
		{"POST", path, `{"items":[]}`, 400, "INVALID_ORDER"},
		{"GET", path + "/abc", "", 400, "INVALID_ID"},
		{"GET", path + "/1", "", 404, "ORDER_NOT_FOUND"},
		{"POST", path, `{"items":[{"name":"Mouse","quantity":2,"price":150}]}`, 201, ""},
		{"GET", path + "/1", "", 200, ""},
		{"GET", path, "", 200, ""},
		{"PATCH", path + "/1/status", `{"status":"paid"}`, 400, "INVALID_STATUS"},
		{"PATCH", path + "/1/status", `{"status":"completed"}`, 409, "INVALID_STATUS_TRANSITION"},
		{"PATCH", path + "/1/status", `{"status":"processing"}`, 200, ""},
		{"GET", path + "/1/history", "", 200, ""},
	}

	ordersCount := 0
	for _, tt := range tests {
		logs.Reset()
		req := httptest.NewRequest(tt.method, tt.path, strings.NewReader(tt.body))
		if tt.path != "/health" {
			req.Header.Set("Authorization", token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, tt.status, w.Code, tt.path)
		require.Equal(t, "application/json", w.Header().Get("Content-Type"))
		var log map[string]any
		require.NoError(t, json.Unmarshal(logs.Bytes(), &log))
		require.Equal(t, tt.method, log["method"])
		require.Equal(t, tt.path, log["path"])
		require.Equal(t, float64(tt.status), log["status"])
		require.Contains(t, log, "duration")
		require.NotEmpty(t, log["request_id"])
		require.Equal(t, w.Header().Get("X-Request-ID"), log["request_id"])

		if tt.code != "" {
			var result map[string]string
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &result))
			require.Len(t, result, 2)
			require.Equal(t, tt.code, result["code"])
			require.NotEmpty(t, result["error"])
			continue
		}

		switch {
		case tt.path == "/health":
			require.JSONEq(t, `{"status":"ok"}`, w.Body.String())
		case tt.path == path && tt.method == "GET":
			var list []order.Order
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &list))
			require.NotNil(t, list)
			require.Len(t, list, ordersCount)
		case strings.HasSuffix(tt.path, "/history"):
			var history []order.StatusChange
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &history))
			require.Len(t, history, 2)
			require.Equal(t, order.StatusNew, history[0].Status)
			require.Equal(t, order.StatusProcessing, history[1].Status)
		default:
			var value order.Order
			require.NoError(t, json.Unmarshal(w.Body.Bytes(), &value))
			require.Equal(t, int64(1), value.ID)
			require.Equal(t, int64(300), value.TotalPrice)
			if tt.method == "POST" {
				ordersCount++
			}
			if tt.method == "PATCH" {
				require.Equal(t, order.StatusProcessing, value.Status)
			} else {
				require.Equal(t, order.StatusNew, value.Status)
			}
		}
	}
}

func TestRecovery(t *testing.T) {
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	router, token := testRouter(t, nil, logger)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/orders", nil)
	req.Header.Set("Authorization", token)
	router.ServeHTTP(w, req)
	require.Equal(t, http.StatusInternalServerError, w.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, w.Body.String())
}
