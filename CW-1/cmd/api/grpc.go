package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"time"

	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"example.com/order-service/internal/shop"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/health"
	"google.golang.org/grpc/health/grpc_health_v1"
)

func connect(key, fallback string) (*grpc.ClientConn, error) {
	return grpc.NewClient(envOrDefault(key, fallback), grpc.WithTransportCredentials(insecure.NewCredentials()))
}

func runRPC(ctx context.Context, role string, logger *slog.Logger) error {
	server := grpc.NewServer()
	address := "127.0.0.1:50051"
	var db *sql.DB
	if role == "orders" || role == "cart" {
		var err error
		db, err = sql.Open("postgres", os.Getenv("DATABASE_URL"))
		if err != nil {
			return err
		}
		defer db.Close()
		startup, cancel := context.WithTimeout(ctx, 20*time.Second)
		defer cancel()
		if err := postgres.Migrate(startup, db, os.DirFS("migrations")); err != nil {
			return err
		}
	}
	switch role {
	case "orders":
		orders := service.NewOrderService(postgres.NewOrderRepository(db))
		pb.RegisterOrdersServer(server, &shop.Orders{Service: orders})
	case "catalog":
		address = "127.0.0.1:50052"
		pb.RegisterCatalogServer(server, &shop.Catalog{})
	case "cart":
		address = "127.0.0.1:50053"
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
		pb.RegisterCartServer(server, &shop.Cart{DB: db, Orders: pb.NewOrdersClient(orders), Catalog: pb.NewCatalogClient(catalog)})
	default:
		return errors.New("unknown SERVICE")
	}
	listener, err := net.Listen("tcp", envOrDefault("GRPC_ADDR", address))
	if err != nil {
		return err
	}
	grpc_health_v1.RegisterHealthServer(server, health.NewServer())
	logger.Info("gRPC server started", "service", role, "address", listener.Addr().String())
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		logger.Info("stopping gRPC server", "service", role)
		timer := time.AfterFunc(30*time.Second, server.Stop)
		defer timer.Stop()
		server.GracefulStop()
		return <-done
	}
}

func healthy() bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if envOrDefault("SERVICE", "api") == "api" {
		req, err := http.NewRequestWithContext(ctx, "GET", "http://127.0.0.1:8080/health", nil)
		if err != nil {
			return false
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 200
	}
	conn, err := grpc.NewClient("127.0.0.1:50051", grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		return false
	}
	defer conn.Close()
	result, err := grpc_health_v1.NewHealthClient(conn).Check(ctx, &grpc_health_v1.HealthCheckRequest{})
	return err == nil && result.Status == grpc_health_v1.HealthCheckResponse_SERVING
}
