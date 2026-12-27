package handler

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"
	"time"

	"example.com/order-service/internal/order"
	"github.com/golang-jwt/jwt/v5"
)

type Auth struct {
	secret []byte
	users  map[string]string
}

func NewAuth(secret, users string) (*Auth, error) {
	if len(secret) < 32 {
		return nil, errors.New("JWT_SECRET must contain at least 32 bytes")
	}
	a := &Auth{secret: []byte(secret), users: make(map[string]string)}
	for _, pair := range strings.Split(users, ",") {
		name, password, ok := strings.Cut(pair, ":")
		if !ok || strings.TrimSpace(name) == "" || password == "" || a.users[name] != "" {
			return nil, errors.New("set DEMO_USERS to name:password pairs separated by commas")
		}
		a.users[name] = password
	}
	return a, nil
}

func (a *Auth) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	password, ok := a.users[in.Username]
	if !ok || subtle.ConstantTimeCompare([]byte(password), []byte(in.Password)) != 1 {
		writeError(w, 401, "invalid credentials", "INVALID_CREDENTIALS")
		return
	}
	claims := jwt.RegisteredClaims{Subject: in.Username, Issuer: "orders-api", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(a.secret)
	if err != nil {
		writeError(w, 500, "internal server error", "INTERNAL_ERROR")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]string{"access_token": token, "token_type": "Bearer"})
}

func (a *Auth) user(header string) (string, bool) {
	scheme, raw, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return "", false
	}
	var claims jwt.RegisteredClaims
	token, err := jwt.ParseWithClaims(raw, &claims, func(token *jwt.Token) (any, error) {
		return a.secret, nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithExpirationRequired(), jwt.WithIssuer("orders-api"))
	if err != nil || !token.Valid {
		return "", false
	}
	_, ok = a.users[claims.Subject]
	return claims.Subject, ok
}

func (a *Auth) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		owner, ok := a.user(r.Header.Get("Authorization"))
		if !ok {
			w.Header().Set("WWW-Authenticate", "Bearer")
			writeError(w, 401, "unauthorized", "UNAUTHORIZED")
			return
		}
		next.ServeHTTP(w, r.WithContext(order.WithOwner(r.Context(), owner)))
	})
}
