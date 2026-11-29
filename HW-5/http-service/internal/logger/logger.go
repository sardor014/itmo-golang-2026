package logger

import (
	"context"
	"log/slog"
	"os"

	"github.com/intamyuto/http-service/internal/contextex"
)

var defaultLogger = slog.New(
	slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}),
)

func SetDefault(l *slog.Logger) {
	defaultLogger = l
}

func With(ctx context.Context, args ...any) context.Context {
	logger := logger(ctx)

	return contextex.WithLogger(ctx, logger.With(args...))
}

func Info(ctx context.Context, msg string, args ...any) {
	logger := logger(ctx)

	logger.Info(msg, args...)
}

func Error(ctx context.Context, msg string, args ...any) {
	logger := logger(ctx)

	logger.Error(msg, args...)
}

func logger(ctx context.Context) *slog.Logger {
	logger, ok := contextex.Logger(ctx)
	if !ok {
		return defaultLogger
	}

	return logger
}
