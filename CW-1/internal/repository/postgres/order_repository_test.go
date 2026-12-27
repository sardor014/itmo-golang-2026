package postgres_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/order"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/require"
)

func testDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL tests")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { admin.Close() })

	schema := fmt.Sprintf("orders_test_%d", time.Now().UnixNano())
	_, err = admin.ExecContext(ctx, "CREATE SCHEMA "+schema)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, err := admin.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, err)
	})

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	query := u.Query()
	query.Set("search_path", schema)
	u.RawQuery = query.Encode()
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { db.Close() })
	require.NoError(t, postgres.Migrate(ctx, db, os.DirFS("../../../migrations")))
	return db
}

func TestPostgresOrders(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	list, err := s.List(ctx)
	require.NoError(t, err)
	require.Empty(t, list)
	_, err = s.GetByID(ctx, 1)
	require.ErrorIs(t, err, order.ErrOrderNotFound)

	in := order.CreateOrderInput{Items: []order.Item{
		{Name: "Keyboard", Quantity: 1, Price: 500},
		{Name: "Mouse", Quantity: 2, Price: 150},
	}}
	first, err := s.Create(ctx, in)
	require.NoError(t, err)
	second, err := s.Create(ctx, in)
	require.NoError(t, err)
	require.NoError(t, postgres.Migrate(ctx, db, os.DirFS("../../../migrations")))
	list, err = s.List(ctx)
	require.NoError(t, err)
	require.Len(t, list, 2)
	require.Equal(t, first.ID, list[0].ID)
	require.Equal(t, second.ID, list[1].ID)
	require.Equal(t, in.Items, list[0].Items)
	require.Equal(t, int64(800), list[0].TotalPrice)
	require.True(t, first.CreatedAt.Equal(list[0].CreatedAt))

	for _, status := range []order.Status{order.StatusProcessing, order.StatusCompleted} {
		_, err := s.UpdateStatus(ctx, first.ID, status)
		require.NoError(t, err)
	}
	_, err = s.UpdateStatus(ctx, first.ID, order.StatusCancelled)
	require.ErrorIs(t, err, order.ErrInvalidStatusTransition)
	got, err := s.GetByID(ctx, first.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusCompleted, got.Status)
	require.Len(t, got.History, 3)
	require.Equal(t, order.StatusNew, got.History[0].Status)
	require.Equal(t, order.StatusProcessing, got.History[1].Status)
	require.Equal(t, order.StatusCompleted, got.History[2].Status)
	require.True(t, got.History[0].ChangedAt.Equal(first.CreatedAt))
}

func TestPostgresRollback(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	in := order.CreateOrderInput{Items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 100}}}
	_, err := db.Exec("ALTER TABLE order_history ADD CONSTRAINT reject_changes CHECK (position < 0)")
	require.NoError(t, err)
	_, err = s.Create(ctx, in)
	require.Error(t, err)
	var count int
	require.NoError(t, db.QueryRow("SELECT (SELECT count(*) FROM orders) + (SELECT count(*) FROM order_items)").Scan(&count))
	require.Zero(t, count)

	_, err = db.Exec("ALTER TABLE order_history DROP CONSTRAINT reject_changes, ADD CONSTRAINT only_initial CHECK (position = 0)")
	require.NoError(t, err)
	value, err := s.Create(ctx, in)
	require.NoError(t, err)
	_, err = s.UpdateStatus(ctx, value.ID, order.StatusProcessing)
	require.Error(t, err)
	got, err := s.GetByID(ctx, value.ID)
	require.NoError(t, err)
	require.Equal(t, order.StatusNew, got.Status)
	require.Len(t, got.History, 1)
}

func TestPostgresConcurrentUpdates(t *testing.T) {
	db := testDatabase(t)
	ctx := context.Background()
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	value, err := s.Create(ctx, order.CreateOrderInput{Items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 100}}})
	require.NoError(t, err)

	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() {
			_, err := s.UpdateStatus(ctx, value.ID, order.StatusProcessing)
			results <- err
		}()
	}
	first, second := <-results, <-results
	if first != nil {
		first, second = second, first
	}
	require.NoError(t, first)
	require.ErrorIs(t, second, order.ErrInvalidStatusTransition)
	history, err := s.History(ctx, value.ID)
	require.NoError(t, err)
	require.Len(t, history, 2)

	tx, err := db.Begin()
	require.NoError(t, err)
	defer tx.Rollback()
	_, err = tx.Exec("LOCK TABLE orders IN ACCESS EXCLUSIVE MODE")
	require.NoError(t, err)
	timeout, cancel := context.WithTimeout(ctx, 100*time.Millisecond)
	defer cancel()
	_, err = s.GetByID(timeout, value.ID)
	require.Error(t, err)
	require.ErrorIs(t, timeout.Err(), context.DeadlineExceeded)
}

func TestPostgresAPI(t *testing.T) {
	db := testDatabase(t)
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	auth, err := handler.NewAuth(strings.Repeat("a", 32), "alice:demo")
	require.NoError(t, err)
	gateway := handler.Gateway{Auth: auth}
	router := gateway.Router(s, logger)
	login := httptest.NewRecorder()
	router.ServeHTTP(login, httptest.NewRequest("POST", "/api/v1/auth/login", strings.NewReader(`{"username":"alice","password":"demo"}`)))
	require.Equal(t, 200, login.Code)
	var result map[string]string
	require.NoError(t, json.Unmarshal(login.Body.Bytes(), &result))
	token := "Bearer " + result["access_token"]
	owner := order.WithOwner(context.Background(), "alice")
	body := `{"items":[{"name":"Mouse","quantity":2,"price":100}]}`
	req := httptest.NewRequest("POST", "/api/v1/orders", strings.NewReader(body))
	req.Header.Set("Authorization", token)
	ctx, cancel := context.WithCancel(req.Context())
	cancel()
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req.WithContext(ctx))
	require.Equal(t, 500, w.Code)
	require.JSONEq(t, `{"error":"internal server error","code":"INTERNAL_ERROR"}`, w.Body.String())
	list, err := s.List(owner)
	require.NoError(t, err)
	require.Empty(t, list)

	w = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/api/v1/orders", strings.NewReader(body))
	req.Header.Set("Authorization", token)
	router.ServeHTTP(w, req)
	require.Equal(t, 201, w.Code)
	list, err = s.List(owner)
	require.NoError(t, err)
	require.Len(t, list, 1)
	require.Equal(t, int64(200), list[0].TotalPrice)
}

func TestMigrationRollback(t *testing.T) {
	db := testDatabase(t)
	for _, file := range []string{"002_shop.down.sql", "001_orders.down.sql"} {
		script, err := os.ReadFile("../../../migrations/" + file)
		require.NoError(t, err)
		_, err = db.Exec(string(script))
		require.NoError(t, err)
	}
	require.NoError(t, postgres.Migrate(context.Background(), db, os.DirFS("../../../migrations")))
	_, err := postgres.NewOrderRepository(db).List(context.Background())
	require.NoError(t, err)
}
