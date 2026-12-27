package shop

import (
	"context"
	"database/sql"

	"example.com/order-service/internal/pb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

type Cart struct {
	pb.UnimplementedCartServer
	DB      *sql.DB
	Catalog pb.CatalogClient
	Orders  pb.OrdersClient
}

func readCart(ctx context.Context, tx *sql.Tx, owner string) (*pb.Basket, error) {
	rows, err := tx.QueryContext(ctx, "SELECT product_id, quantity FROM cart_items WHERE owner_name=$1 ORDER BY product_id", owner)
	if err != nil {
		return nil, rpcError(err)
	}
	defer rows.Close()
	result := &pb.Basket{}
	for rows.Next() {
		item := &pb.CartItem{}
		if err := rows.Scan(&item.ProductId, &item.Quantity); err != nil {
			return nil, rpcError(err)
		}
		result.Items = append(result.Items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, rpcError(err)
	}
	return result, nil
}

func (s *Cart) Get(ctx context.Context, in *pb.User) (*pb.Basket, error) {
	tx, err := s.DB.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, rpcError(err)
	}
	defer tx.Rollback()
	return readCart(ctx, tx, in.Owner)
}

func (s *Cart) Add(ctx context.Context, in *pb.CartItem) (*pb.Basket, error) {
	if in.Quantity < 1 || in.Quantity > 1000000 {
		return nil, status.Error(codes.InvalidArgument, "invalid quantity")
	}
	if _, err := s.Catalog.Get(ctx, &pb.ProductID{Id: in.ProductId}); err != nil {
		return nil, err
	}
	return s.change(ctx, in, false)
}

func (s *Cart) Remove(ctx context.Context, in *pb.CartItem) (*pb.Basket, error) {
	return s.change(ctx, in, true)
}

func (s *Cart) change(ctx context.Context, in *pb.CartItem, remove bool) (*pb.Basket, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, rpcError(err)
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO carts(owner_name) VALUES($1)
 ON CONFLICT (owner_name) DO UPDATE SET version=excluded.version`, in.Owner)
	if err != nil {
		return nil, rpcError(err)
	}
	var result sql.Result
	if remove {
		result, err = tx.ExecContext(ctx, "DELETE FROM cart_items WHERE owner_name=$1 AND product_id=$2", in.Owner, in.ProductId)
	} else {
		result, err = tx.ExecContext(ctx, `INSERT INTO cart_items(owner_name,product_id,quantity) VALUES($1,$2,$3)
  ON CONFLICT (owner_name,product_id) DO UPDATE SET quantity=cart_items.quantity+excluded.quantity
  WHERE cart_items.quantity+excluded.quantity<=1000000`, in.Owner, in.ProductId, in.Quantity)
	}
	if err != nil {
		return nil, rpcError(err)
	}
	count, err := result.RowsAffected()
	if err != nil {
		return nil, rpcError(err)
	}
	if count == 0 {
		if remove {
			return nil, status.Error(codes.NotFound, "cart item not found")
		}
		return nil, status.Error(codes.InvalidArgument, "invalid quantity")
	}
	cart, err := readCart(ctx, tx, in.Owner)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, rpcError(err)
	}
	return cart, nil
}

func (s *Cart) Checkout(ctx context.Context, in *pb.User) (*pb.Order, error) {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, rpcError(err)
	}
	defer tx.Rollback()
	var version int64
	err = tx.QueryRowContext(ctx, "SELECT version FROM carts WHERE owner_name=$1 FOR UPDATE", in.Owner).Scan(&version)
	if err == sql.ErrNoRows {
		return nil, status.Error(codes.FailedPrecondition, "empty cart")
	}
	if err != nil {
		return nil, rpcError(err)
	}
	cart, err := readCart(ctx, tx, in.Owner)
	if err != nil {
		return nil, err
	}
	if len(cart.Items) == 0 {
		return nil, status.Error(codes.FailedPrecondition, "empty cart")
	}

	request := &pb.CreateOrder{Owner: in.Owner, CheckoutId: version}
	for _, item := range cart.Items {
		product, err := s.Catalog.Get(ctx, &pb.ProductID{Id: item.ProductId})
		if err != nil {
			return nil, err
		}
		request.Items = append(request.Items, &pb.Item{Name: product.Name, Price: product.Price, Quantity: item.Quantity})
	}
	value, err := s.Orders.Create(ctx, request)
	if err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM carts WHERE owner_name=$1", in.Owner); err != nil {
		return nil, rpcError(err)
	}
	if err := tx.Commit(); err != nil {
		return nil, rpcError(err)
	}
	return value, nil
}
