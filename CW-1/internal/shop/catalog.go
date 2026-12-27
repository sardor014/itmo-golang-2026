package shop

import (
	"context"

	"example.com/order-service/internal/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Catalog struct {
	pb.UnimplementedCatalogServer
}

var products = []*pb.Product{
	{Id: 1, Name: "Keyboard", Price: 150000},
	{Id: 2, Name: "Mouse", Price: 75000},
	{Id: 3, Name: "Monitor", Price: 1200000},
}

func (s *Catalog) List(context.Context, *pb.Empty) (*pb.Products, error) {
	return &pb.Products{Products: products}, nil
}

func (s *Catalog) Get(ctx context.Context, in *pb.ProductID) (*pb.Product, error) {
	for _, p := range products {
		if p.Id == in.Id {
			return p, nil
		}
	}
	return nil, status.Error(codes.NotFound, "product not found")
}
