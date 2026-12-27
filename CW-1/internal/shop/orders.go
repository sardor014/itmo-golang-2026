package shop

import (
	"context"
	"errors"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/service"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Orders struct {
	pb.UnimplementedOrdersServer
	Service *service.OrderService
}

func rpcError(err error) error {
	switch {
	case errors.Is(err, order.ErrInvalidOrder), errors.Is(err, order.ErrInvalidStatus):
		return status.Error(codes.InvalidArgument, err.Error())
	case errors.Is(err, order.ErrOrderNotFound):
		return status.Error(codes.NotFound, err.Error())
	case errors.Is(err, order.ErrInvalidStatusTransition):
		return status.Error(codes.FailedPrecondition, err.Error())
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return status.FromContextError(err).Err()
	default:
		return status.Error(codes.Internal, "internal server error")
	}
}

func itemsToProto(items []order.Item) []*pb.Item {
	result := make([]*pb.Item, 0, len(items))
	for _, item := range items {
		result = append(result, &pb.Item{Name: item.Name, Price: item.Price, Quantity: int64(item.Quantity)})
	}
	return result
}

func itemsFromProto(items []*pb.Item) []order.Item {
	result := make([]order.Item, 0, len(items))
	for _, item := range items {
		result = append(result, order.Item{Name: item.Name, Price: item.Price, Quantity: int(item.Quantity)})
	}
	return result
}

func orderResponse(value order.Order, err error) (*pb.Order, error) {
	if err != nil {
		return nil, rpcError(err)
	}
	return &pb.Order{Id: value.ID, Items: itemsToProto(value.Items), Status: string(value.Status), TotalPrice: value.TotalPrice, CreatedAtUs: value.CreatedAt.UnixMicro()}, nil
}

func (s *Orders) Create(ctx context.Context, in *pb.CreateOrder) (*pb.Order, error) {
	input := order.CreateOrderInput{Items: itemsFromProto(in.Items), CheckoutID: in.CheckoutId}
	return orderResponse(s.Service.Create(order.WithOwner(ctx, in.Owner), input))
}

func (s *Orders) Get(ctx context.Context, in *pb.OrderRequest) (*pb.Order, error) {
	return orderResponse(s.Service.GetByID(order.WithOwner(ctx, in.Owner), in.Id))
}

func (s *Orders) UpdateStatus(ctx context.Context, in *pb.OrderRequest) (*pb.Order, error) {
	return orderResponse(s.Service.UpdateStatus(order.WithOwner(ctx, in.Owner), in.Id, order.Status(in.Status)))
}

func (s *Orders) List(ctx context.Context, in *pb.User) (*pb.OrderList, error) {
	list, err := s.Service.List(order.WithOwner(ctx, in.Owner))
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.OrderList{}
	for _, v := range list {
		item, _ := orderResponse(v, nil)
		out.Orders = append(out.Orders, item)
	}
	return out, nil
}

func (s *Orders) History(ctx context.Context, in *pb.OrderRequest) (*pb.Changes, error) {
	history, err := s.Service.History(order.WithOwner(ctx, in.Owner), in.Id)
	if err != nil {
		return nil, rpcError(err)
	}
	out := &pb.Changes{}
	for _, v := range history {
		out.History = append(out.History, &pb.Change{Status: string(v.Status), ChangedAtUs: v.ChangedAt.UnixMicro()})
	}
	return out, nil
}

type OrderClient struct {
	Client pb.OrdersClient
}

func FromProto(v *pb.Order) order.Order {
	return order.Order{ID: v.Id, Items: itemsFromProto(v.Items), Status: order.Status(v.Status), TotalPrice: v.TotalPrice, CreatedAt: time.UnixMicro(v.CreatedAtUs).UTC()}
}

func readOrder(v *pb.Order, err error) (order.Order, error) {
	if err != nil {
		return order.Order{}, err
	}
	return FromProto(v), nil
}

func (c OrderClient) Create(ctx context.Context, in order.CreateOrderInput) (order.Order, error) {
	return readOrder(c.Client.Create(ctx, &pb.CreateOrder{Owner: order.Owner(ctx), Items: itemsToProto(in.Items)}))
}

func (c OrderClient) GetByID(ctx context.Context, id int64) (order.Order, error) {
	return readOrder(c.Client.Get(ctx, &pb.OrderRequest{Owner: order.Owner(ctx), Id: id}))
}

func (c OrderClient) UpdateStatus(ctx context.Context, id int64, next order.Status) (order.Order, error) {
	return readOrder(c.Client.UpdateStatus(ctx, &pb.OrderRequest{Owner: order.Owner(ctx), Id: id, Status: string(next)}))
}

func (c OrderClient) List(ctx context.Context) ([]order.Order, error) {
	list, err := c.Client.List(ctx, &pb.User{Owner: order.Owner(ctx)})
	if err != nil {
		return nil, err
	}
	out := make([]order.Order, 0, len(list.Orders))
	for _, v := range list.Orders {
		out = append(out, FromProto(v))
	}
	return out, nil
}

func (c OrderClient) History(ctx context.Context, id int64) ([]order.StatusChange, error) {
	changes, err := c.Client.History(ctx, &pb.OrderRequest{Owner: order.Owner(ctx), Id: id})
	if err != nil {
		return nil, err
	}
	out := make([]order.StatusChange, 0, len(changes.History))
	for _, v := range changes.History {
		out = append(out, order.StatusChange{Status: order.Status(v.Status), ChangedAt: time.UnixMicro(v.ChangedAtUs).UTC()})
	}
	return out, nil
}
