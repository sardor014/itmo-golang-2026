package main

import (
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"runtime"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/repository/memory"
	"example.com/order-service/internal/service"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	repository := memory.NewOrderRepository()
	orderService := service.NewOrderService(repository)
	router := handler.NewRouter(orderService, logger)

	address := envOrDefault("HTTP_ADDR", ":8080")
	listener, err := net.Listen("tcp", address)
	if err != nil {
		logger.Error("failed to start HTTP server", "error", err)
		os.Exit(1)
	}

	logger.Info("HTTP server started", "address", listener.Addr().String())
	go openDocs(listener.Addr().String(), logger)

	server := &http.Server{Handler: router}
	if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
		logger.Error("HTTP server stopped", slog.String("error", err.Error()))
		os.Exit(1)
	}
}

func openDocs(address string, logger *slog.Logger) {
	host, port, err := net.SplitHostPort(address)
	if err != nil {
		logger.Warn("invalid server address", "error", err)
		return
	}
	if host == "::" || host == "0.0.0.0" {
		host = "localhost"
	}
	url := "http://" + net.JoinHostPort(host, port) + "/docs"

	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}

	if err := cmd.Run(); err != nil {
		logger.Warn("failed to open Swagger UI", "url", url, "error", err)
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
