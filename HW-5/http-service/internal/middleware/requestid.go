package middleware

import (
	"log/slog"
	"net/http"
	"uuid"

	"github.com/intamyuto/http-service/internal/contextex"
	"github.com/intamyuto/http-service/internal/logger"
)

func RequestId(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestId := uuid.NewV7()

		ctx := r.Context()

		ctx = contextex.WithRequestId(ctx, requestId.String())

		ctx = logger.With(ctx, slog.String("request_id", requestId.String()))

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
