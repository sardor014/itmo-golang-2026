package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"uuid"

	"github.com/go-chi/chi/v5"
	"github.com/intamyuto/http-service/internal/domain"
	"github.com/intamyuto/http-service/internal/logger"
)

type UserService interface {
	Get(context.Context) ([]domain.User, error)
	GetById(context.Context, string) (domain.User, error)
	Create(context.Context, string, domain.CreateUser) (domain.User, error)
	Update(context.Context, string, domain.User) error
	Delete(context.Context, string) error
}

type UserHandler struct {
	service UserService
}

func NewUserHandler(service UserService) *UserHandler {
	return &UserHandler{service: service}
}

type createUserResponse struct {
	ID string `json:"id"`
}

func (h *UserHandler) List(w http.ResponseWriter, r *http.Request) {
	users, err := h.service.Get(r.Context())
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, users)
}

func (h *UserHandler) Create(w http.ResponseWriter, r *http.Request) {
	in, err := decodeUserInput(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	user, err := h.service.Create(r.Context(), uuid.NewV7().String(), in)
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, createUserResponse{ID: user.ID})
}

func (h *UserHandler) GetById(w http.ResponseWriter, r *http.Request) {
	user, err := h.service.GetById(r.Context(), chi.URLParam(r, "user_id"))
	if err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Update(w http.ResponseWriter, r *http.Request) {
	userId := chi.URLParam(r, "user_id")

	in, err := decodeUserInput(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	user := domain.User{ID: userId, Name: in.Name, Age: in.Age}
	if err := h.service.Update(r.Context(), userId, user); err != nil {
		writeServiceError(w, r, err)
		return
	}

	writeJSON(w, http.StatusOK, user)
}

func (h *UserHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.service.Delete(r.Context(), chi.URLParam(r, "user_id")); err != nil {
		writeServiceError(w, r, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, domain.ErrUserNotFound) {
		writeError(w, http.StatusNotFound, err.Error())
		return
	}

	logger.Error(r.Context(), "user service failed", slog.String("error", err.Error()))
	writeError(w, http.StatusInternalServerError, "internal server error")
}

func decodeUserInput(r *http.Request) (domain.CreateUser, error) {
	var in domain.UserInput
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		return domain.CreateUser{}, errors.New("invalid json")
	}

	return in.Validate()
}
