package handler

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/intamyuto/http-service/internal/middleware"
)

func NewRouter(users UserService) http.Handler {
	r := chi.NewRouter()

	r.Use(middleware.RequestId)
	r.Use(middleware.Logging)
	r.Use(middleware.Recoverer)

	r.Get("/healthz", Healthz)

	h := NewUserHandler(users)
	r.Get("/users", h.List)
	r.Post("/users", h.Create)
	r.Get("/users/{user_id}", h.GetById)
	r.Put("/users/{user_id}", h.Update)
	r.Delete("/users/{user_id}", h.Delete)

	return r
}
