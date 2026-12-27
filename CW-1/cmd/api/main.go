package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"syscall"
	"time"

	"example.com/order-service/internal/handler"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/shop"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)
	if len(os.Args) == 2 && os.Args[1] == "health" {
		if !healthy() {
			os.Exit(1)
		}
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := run(ctx, logger)
	stop()
	if err != nil {
		logger.Error("server failed", "error", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, logger *slog.Logger) error {
	role := envOrDefault("SERVICE", "api")
	if role != "api" {
		return runRPC(ctx, role, logger)
	}

	auth, err := handler.NewAuth(os.Getenv("JWT_SECRET"), os.Getenv("DEMO_USERS"))
	if err != nil {
		return err
	}
	orders, err := connect("ORDERS_ADDR", "127.0.0.1:50051")
	if err != nil {
		return err
	}
	defer orders.Close()
	catalog, err := connect("CATALOG_ADDR", "127.0.0.1:50052")
	if err != nil {
		return err
	}
	defer catalog.Close()
	cart, err := connect("CART_ADDR", "127.0.0.1:50053")
	if err != nil {
		return err
	}
	defer cart.Close()
	gateway := handler.Gateway{Auth: auth, Catalog: pb.NewCatalogClient(catalog), Cart: pb.NewCartClient(cart)}
	orderService := shop.OrderClient{Client: pb.NewOrdersClient(orders)}
	server := &http.Server{
		Handler:           gateway.Router(orderService, logger),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	listener, err := net.Listen("tcp", envOrDefault("HTTP_ADDR", ":8080"))
	if err != nil {
		return err
	}

	logger.Info("HTTP server started", "address", listener.Addr().String())
	done := make(chan error, 1)
	go func() {
		done <- server.Serve(listener)
	}()
	if os.Getenv("OPEN_BROWSER") != "false" {
		go openDocs(listener.Addr().String(), logger)
	}

	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		logger.Info("stopping HTTP server")
	}

	shutdown, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.Shutdown(shutdown); err != nil {
		server.Close()
		return err
	}
	logger.Info("HTTP server stopped")
	return nil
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
