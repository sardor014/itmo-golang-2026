package postgres_test

import (
	"context"
	"net"
	"testing"
	"time"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/pb"
	"example.com/order-service/internal/repository/postgres"
	"example.com/order-service/internal/service"
	"example.com/order-service/internal/shop"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
)

func TestShop(t *testing.T) {
	db := testDatabase(t)
	s := service.NewOrderService(postgres.NewOrderRepository(db))
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	conn, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	defer conn.Close()
	server := grpc.NewServer()
	defer server.Stop()
	pb.RegisterOrdersServer(server, &shop.Orders{Service: s})
	pb.RegisterCatalogServer(server, &shop.Catalog{})
	pb.RegisterCartServer(server, &shop.Cart{DB: db, Catalog: pb.NewCatalogClient(conn), Orders: pb.NewOrdersClient(conn)})
	go server.Serve(listener)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cart := pb.NewCartClient(conn)
	alice := &pb.User{Owner: "alice"}
	bob := &pb.User{Owner: "bob"}
	item := &pb.CartItem{Owner: "alice", ProductId: 1, Quantity: 2}
	_, err = cart.Add(ctx, item)
	require.NoError(t, err)
	basket, err := cart.Add(ctx, item)
	require.NoError(t, err)
	require.Len(t, basket.Items, 1)
	require.Equal(t, int64(4), basket.Items[0].Quantity)
	basket, err = cart.Get(ctx, bob)
	require.NoError(t, err)
	require.Empty(t, basket.Items)
	_, err = cart.Checkout(ctx, bob)
	require.Equal(t, codes.FailedPrecondition, status.Code(err))

	var version int64
	require.NoError(t, db.QueryRow("SELECT version FROM carts WHERE owner_name='alice'").Scan(&version))
	owner := order.WithOwner(ctx, "alice")
	first, err := s.Create(owner, order.CreateOrderInput{CheckoutID: version, Items: []order.Item{{Name: "Keyboard", Quantity: 4, Price: 150000}}})
	require.NoError(t, err)
	created, err := cart.Checkout(ctx, alice)
	require.NoError(t, err)
	require.Equal(t, first.ID, created.Id)
	orders, err := s.List(owner)
	require.NoError(t, err)
	require.Len(t, orders, 1)
	for _, other := range []context.Context{ctx, order.WithOwner(ctx, "bob")} {
		values, err := s.List(other)
		require.NoError(t, err)
		require.Empty(t, values)
		_, err = s.UpdateStatus(other, first.ID, order.StatusProcessing)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
		_, err = s.History(other, first.ID)
		require.ErrorIs(t, err, order.ErrOrderNotFound)
	}
	basket, err = cart.Get(ctx, alice)
	require.NoError(t, err)
	require.Empty(t, basket.Items)
	_, err = cart.Add(ctx, item)
	require.NoError(t, err)
	second, err := cart.Checkout(ctx, alice)
	require.NoError(t, err)
	require.NotEqual(t, first.ID, second.Id)
	require.Equal(t, int64(300000), second.TotalPrice)
}
