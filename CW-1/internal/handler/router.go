package handler

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"example.com/order-service/internal/order"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

type OrderService interface {
	Create(ctx context.Context, input order.CreateOrderInput) (order.Order, error)
	GetByID(ctx context.Context, id int64) (order.Order, error)
	List(ctx context.Context) ([]order.Order, error)
	UpdateStatus(ctx context.Context, id int64, status order.Status) (order.Order, error)
	History(ctx context.Context, id int64) ([]order.StatusChange, error)
}

type Handler struct {
	service OrderService
}

func (g *Gateway) Router(service OrderService, logger *slog.Logger) http.Handler {
	h := &Handler{service: service}
	router := chi.NewRouter()
	router.Use(middleware.RequestID)
	router.Use(requestLoggingMiddleware(logger))
	router.Use(recoveryMiddleware(logger))

	router.NotFound(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusNotFound, "not found", "NOT_FOUND")
	})
	router.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, http.StatusMethodNotAllowed, "method not allowed", "METHOD_NOT_ALLOWED")
	})

	router.Get("/docs", swaggerUI)
	router.Get("/docs/", swaggerUI)
	router.Get("/docs/openapi.yaml", func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "docs/openapi.yaml")
	})
	router.Get("/swagger", http.RedirectHandler("/docs", http.StatusFound).ServeHTTP)
	router.Get("/swagger/", http.RedirectHandler("/docs", http.StatusFound).ServeHTTP)

	router.Get("/health", h.health)
	router.Post("/api/v1/auth/login", g.Auth.login)
	router.Get("/api/v1/products", g.products)
	router.Get("/api/v1/products/{id}", g.product)
	router.Route("/api/v1/cart", func(r chi.Router) {
		r.Use(g.Auth.middleware)
		r.Get("/", g.getCart)
		r.Post("/items", g.add)
		r.Delete("/items/{id}", g.remove)
		r.Post("/checkout", g.checkout)
	})
	router.Route("/api/v1/orders", func(r chi.Router) {
		r.Use(g.Auth.middleware)
		r.Post("/", h.Create)
		r.Get("/", h.List)
		r.Get("/{id}", h.GetByID)
		r.Patch("/{id}/status", h.UpdateStatus)
		r.Get("/{id}/history", h.History)
	})

	return router
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func swaggerUI(w http.ResponseWriter, r *http.Request) {
	http.ServeFile(w, r, "docs/swagger.html")
}

type errorResponse struct {
	Error string `json:"error"`
	Code  string `json:"code"`
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
