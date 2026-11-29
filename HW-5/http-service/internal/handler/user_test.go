package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"uuid"

	"github.com/intamyuto/http-service/internal/domain"
	"github.com/intamyuto/http-service/internal/logger"
)

func TestMain(m *testing.M) {
	logger.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

var errNotImplemented = errors.New("not implemented")

type fakeUserService struct {
	get     func(context.Context) ([]domain.User, error)
	getById func(context.Context, string) (domain.User, error)
	create  func(context.Context, string, domain.CreateUser) (domain.User, error)
	update  func(context.Context, string, domain.User) error
	delete  func(context.Context, string) error
}

func (f *fakeUserService) Get(ctx context.Context) ([]domain.User, error) {
	if f.get == nil {
		return nil, errNotImplemented
	}
	return f.get(ctx)
}

func (f *fakeUserService) GetById(ctx context.Context, id string) (domain.User, error) {
	if f.getById == nil {
		return domain.User{}, errNotImplemented
	}
	return f.getById(ctx, id)
}

func (f *fakeUserService) Create(ctx context.Context, id string, in domain.CreateUser) (domain.User, error) {
	if f.create == nil {
		return domain.User{}, errNotImplemented
	}
	return f.create(ctx, id, in)
}

func (f *fakeUserService) Update(ctx context.Context, id string, u domain.User) error {
	if f.update == nil {
		return errNotImplemented
	}
	return f.update(ctx, id, u)
}

func (f *fakeUserService) Delete(ctx context.Context, id string) error {
	if f.delete == nil {
		return errNotImplemented
	}
	return f.delete(ctx, id)
}

func do(t *testing.T, svc UserService, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	NewRouter(svc).ServeHTTP(rec, req)

	return rec
}

func decode[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()

	var v T
	if err := json.Unmarshal(rec.Body.Bytes(), &v); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return v
}

func assertStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()

	if rec.Code != want {
		t.Fatalf("status = %d, want %d, body = %q", rec.Code, want, rec.Body.String())
	}
}

func assertError(t *testing.T, rec *httptest.ResponseRecorder, want string) {
	t.Helper()

	if got := decode[errorResponse](t, rec).Error; got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestHealthz(t *testing.T) {
	rec := do(t, &fakeUserService{}, http.MethodGet, "/healthz", "")

	assertStatus(t, rec, http.StatusOK)
	if got := rec.Body.String(); got != "ok" {
		t.Fatalf("body = %q, want %q", got, "ok")
	}
}

func TestCreateUser(t *testing.T) {
	var gotId string
	var gotIn domain.CreateUser
	svc := &fakeUserService{
		create: func(_ context.Context, id string, in domain.CreateUser) (domain.User, error) {
			gotId, gotIn = id, in
			return domain.User{ID: id, Name: in.Name, Age: in.Age}, nil
		},
	}

	rec := do(t, svc, http.MethodPost, "/users", `{"name": "Alice", "age": 30}`)

	assertStatus(t, rec, http.StatusOK)
	resp := decode[map[string]string](t, rec)
	if len(resp) != 1 || resp["id"] != gotId {
		t.Fatalf("response = %v, want {id: %q}", resp, gotId)
	}
	id, err := uuid.Parse(gotId)
	if err != nil {
		t.Fatalf("id %q is not a uuid: %v", gotId, err)
	}
	if v := id[6] >> 4; v != 7 {
		t.Fatalf("uuid version = %d, want 7", v)
	}
	if want := (domain.CreateUser{Name: "Alice", Age: 30}); gotIn != want {
		t.Fatalf("service got %+v, want %+v", gotIn, want)
	}
}

func TestCreateUserBadRequest(t *testing.T) {
	tests := []struct {
		name    string
		body    string
		wantErr string
	}{
		{"empty body", "", "invalid json"},
		{"malformed json", `{"name": "Alice",`, "invalid json"},
		{"wrong type", `{"name": "Alice", "age": "30"}`, "invalid json"},
		{"missing name", `{"age": 30}`, "name is required"},
		{"blank name", `{"name": "   ", "age": 30}`, "name is required"},
		{"missing age", `{"name": "Alice"}`, "age is required"},
		{"missing both", `{}`, "name is required; age is required"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc := &fakeUserService{
				create: func(context.Context, string, domain.CreateUser) (domain.User, error) {
					t.Fatal("service must not be called on invalid input")
					return domain.User{}, nil
				},
			}

			rec := do(t, svc, http.MethodPost, "/users", tt.body)

			assertStatus(t, rec, http.StatusBadRequest)
			assertError(t, rec, tt.wantErr)
		})
	}
}

func TestCreateUserServiceError(t *testing.T) {
	svc := &fakeUserService{
		create: func(context.Context, string, domain.CreateUser) (domain.User, error) {
			return domain.User{}, errors.New("db is down")
		},
	}

	rec := do(t, svc, http.MethodPost, "/users", `{"name": "Alice", "age": 30}`)

	assertStatus(t, rec, http.StatusInternalServerError)
	assertError(t, rec, "internal server error")
}

func TestListUsers(t *testing.T) {
	users := []domain.User{
		{ID: "1", Name: "Alice", Age: 30},
		{ID: "2", Name: "Bob", Age: 25},
	}
	svc := &fakeUserService{
		get: func(context.Context) ([]domain.User, error) { return users, nil },
	}

	rec := do(t, svc, http.MethodGet, "/users", "")

	assertStatus(t, rec, http.StatusOK)
	got := decode[[]domain.User](t, rec)
	if len(got) != len(users) || got[0] != users[0] || got[1] != users[1] {
		t.Fatalf("users = %+v, want %+v", got, users)
	}
}

func TestGetUser(t *testing.T) {
	want := domain.User{ID: "42", Name: "Alice", Age: 30}
	svc := &fakeUserService{
		getById: func(_ context.Context, id string) (domain.User, error) {
			if id != want.ID {
				return domain.User{}, domain.ErrUserNotFound
			}
			return want, nil
		},
	}

	t.Run("found", func(t *testing.T) {
		rec := do(t, svc, http.MethodGet, "/users/42", "")

		assertStatus(t, rec, http.StatusOK)
		if got := decode[domain.User](t, rec); got != want {
			t.Fatalf("user = %+v, want %+v", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := do(t, svc, http.MethodGet, "/users/43", "")

		assertStatus(t, rec, http.StatusNotFound)
		assertError(t, rec, "user not found")
	})
}

func TestUpdateUser(t *testing.T) {
	var gotId string
	var gotUser domain.User
	svc := &fakeUserService{
		update: func(_ context.Context, id string, u domain.User) error {
			if id != "42" {
				return domain.ErrUserNotFound
			}
			gotId, gotUser = id, u
			return nil
		},
	}

	t.Run("ok", func(t *testing.T) {
		rec := do(t, svc, http.MethodPut, "/users/42", `{"name": "Bob", "age": 31}`)

		assertStatus(t, rec, http.StatusOK)
		want := domain.User{ID: "42", Name: "Bob", Age: 31}
		if gotId != "42" || gotUser != want {
			t.Fatalf("service got (%q, %+v), want (%q, %+v)", gotId, gotUser, "42", want)
		}
		if got := decode[domain.User](t, rec); got != want {
			t.Fatalf("response = %+v, want %+v", got, want)
		}
	})

	t.Run("not found", func(t *testing.T) {
		rec := do(t, svc, http.MethodPut, "/users/43", `{"name": "Bob", "age": 31}`)

		assertStatus(t, rec, http.StatusNotFound)
	})

	t.Run("invalid body", func(t *testing.T) {
		rec := do(t, svc, http.MethodPut, "/users/42", `{"name": ""}`)

		assertStatus(t, rec, http.StatusBadRequest)
		assertError(t, rec, "name is required; age is required")
	})
}

func TestDeleteUser(t *testing.T) {
	svc := &fakeUserService{
		delete: func(_ context.Context, id string) error {
			if id != "42" {
				return domain.ErrUserNotFound
			}
			return nil
		},
	}

	t.Run("ok", func(t *testing.T) {
		rec := do(t, svc, http.MethodDelete, "/users/42", "")

		assertStatus(t, rec, http.StatusNoContent)
	})

	t.Run("not found", func(t *testing.T) {
		rec := do(t, svc, http.MethodDelete, "/users/43", "")

		assertStatus(t, rec, http.StatusNotFound)
	})
}

func TestPanicReturns500(t *testing.T) {
	svc := &fakeUserService{
		get: func(context.Context) ([]domain.User, error) { panic("boom") },
	}

	rec := do(t, svc, http.MethodGet, "/users", "")

	assertStatus(t, rec, http.StatusInternalServerError)
}
