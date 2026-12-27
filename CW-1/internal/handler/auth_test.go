package handler_test

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/require"
)

func TestLogin(t *testing.T) {
	secret := strings.Repeat("a", 32)
	auth, err := handler.NewAuth(secret, "alice:demo,bob:demo")
	require.NoError(t, err)
	gateway := handler.Gateway{Auth: auth}
	router := gateway.Router(service.NewOrderService(memory.NewOrderRepository()), slog.New(slog.NewJSONHandler(io.Discard, nil)))
	request := func(method, path, body, token string, code int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/v1/"+path, strings.NewReader(body))
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		require.Equal(t, code, w.Code)
		return w.Body.String()
	}
	request("POST", "auth/login", `{"username":"alice","password":"wrong"}`, "", 401)
	body := request("POST", "auth/login", `{"username":"alice","password":"demo"}`, "", 200)
	var result map[string]string
	require.NoError(t, json.Unmarshal([]byte(body), &result))
	require.NotEmpty(t, result["access_token"])
	request("POST", "orders", `{"items":[{"name":"Tea","price":100,"quantity":1}]}`, result["access_token"], 201)
	request("GET", "orders/1", "", result["access_token"], 200)
	for _, route := range []struct{ method, path string }{
		{"POST", "orders"}, {"GET", "orders"}, {"GET", "orders/1"},
		{"PATCH", "orders/1/status"}, {"GET", "orders/1/history"},
	} {
		body := request(route.method, route.path, "", "", 401)
		require.JSONEq(t, `{"error":"unauthorized","code":"UNAUTHORIZED"}`, body)
	}
	body = request("POST", "auth/login", `{"username":"bob","password":"demo"}`, "", 200)
	var bob map[string]string
	require.NoError(t, json.Unmarshal([]byte(body), &bob))
	request("GET", "orders/1", "", bob["access_token"], 404)
	require.JSONEq(t, "[]", request("GET", "orders", "", bob["access_token"], 200))
	request("GET", "cart", "", "", 401)
	request("GET", "orders", "", "invalid", 401)
	claims := jwt.RegisteredClaims{Issuer: "orders-api", Subject: "alice", ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Minute))}
	expired, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secret))
	require.NoError(t, err)
	request("GET", "cart", "", expired, 401)
	request("GET", "orders", "", expired, 401)
}
