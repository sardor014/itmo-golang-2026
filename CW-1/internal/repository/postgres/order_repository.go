package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"example.com/order-service/internal/order"
	_ "github.com/lib/pq"
)

type OrderRepository struct {
	db *sql.DB
}

func NewOrderRepository(db *sql.DB) *OrderRepository {
	return &OrderRepository{db: db}
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	if len(value.History) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	err = tx.QueryRowContext(ctx,
		`INSERT INTO orders (total_price, status, created_at, owner_name, checkout_id)
         VALUES ($1, $2, $3, $4, NULLIF($5::bigint, 0))
         ON CONFLICT (owner_name, checkout_id) DO NOTHING RETURNING id`,
		value.TotalPrice, value.Status, value.CreatedAt, order.Owner(ctx), value.CheckoutID).Scan(&value.ID)
	if errors.Is(err, sql.ErrNoRows) {
		tx.Rollback()
		return scanOrder(r.db.QueryRowContext(ctx, selectOrders+" WHERE o.owner_name=$1 AND o.checkout_id=$2", order.Owner(ctx), value.CheckoutID))
	}
	if err != nil {
		return order.Order{}, err
	}

	for i, item := range value.Items {
		_, err := tx.ExecContext(ctx,
			"INSERT INTO order_items (order_id, position, name, quantity, price) VALUES ($1, $2, $3, $4, $5)",
			value.ID, i, item.Name, item.Quantity, item.Price)
		if err != nil {
			return order.Order{}, err
		}
	}

	if err := saveChange(ctx, tx, value.ID, 0, value.History[0]); err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func saveChange(ctx context.Context, tx *sql.Tx, id int64, position int, change order.StatusChange) error {
	_, err := tx.ExecContext(ctx,
		"INSERT INTO order_history (order_id, position, status, changed_at) VALUES ($1, $2, $3, $4)",
		id, position, change.Status, change.ChangedAt)
	return err
}

const selectOrders = `
 SELECT o.id, o.total_price, o.status, o.created_at,
   (SELECT json_agg(json_build_object('name', name, 'quantity', quantity, 'price', price) ORDER BY position)
    FROM order_items WHERE order_id = o.id),
   (SELECT json_agg(json_build_object('status', status, 'changed_at', changed_at) ORDER BY position)
    FROM order_history WHERE order_id = o.id)
 FROM orders o`

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	row := r.db.QueryRowContext(ctx, selectOrders+" WHERE o.id = $1 AND o.owner_name = $2", id, order.Owner(ctx))
	value, err := scanOrder(row)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	return value, err
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	rows, err := r.db.QueryContext(ctx, selectOrders+" WHERE o.owner_name = $1 ORDER BY o.id", order.Owner(ctx))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	orders := make([]order.Order, 0)
	for rows.Next() {
		value, err := scanOrder(rows)
		if err != nil {
			return nil, err
		}
		orders = append(orders, value)
	}
	return orders, rows.Err()
}

type scanner interface {
	Scan(...any) error
}

func scanOrder(row scanner) (order.Order, error) {
	var value order.Order
	var items, history []byte
	err := row.Scan(&value.ID, &value.TotalPrice, &value.Status, &value.CreatedAt, &items, &history)
	if err != nil {
		return order.Order{}, err
	}
	if err := json.Unmarshal(items, &value.Items); err != nil {
		return order.Order{}, err
	}
	if err := json.Unmarshal(history, &value.History); err != nil {
		return order.Order{}, err
	}
	return value, nil
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order, previous order.Status) (order.Order, error) {
	if len(value.History) == 0 {
		return order.Order{}, order.ErrInvalidOrder
	}
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return order.Order{}, err
	}
	defer tx.Rollback()

	var current order.Status
	err = tx.QueryRowContext(ctx, "SELECT status FROM orders WHERE id = $1 AND owner_name = $2 FOR UPDATE", value.ID, order.Owner(ctx)).Scan(&current)
	if errors.Is(err, sql.ErrNoRows) {
		return order.Order{}, order.ErrOrderNotFound
	}
	if err != nil {
		return order.Order{}, err
	}
	if current != previous {
		return order.Order{}, order.ErrInvalidStatusTransition
	}

	_, err = tx.ExecContext(ctx, "UPDATE orders SET status = $1 WHERE id = $2", value.Status, value.ID)
	if err != nil {
		return order.Order{}, err
	}
	last := len(value.History) - 1
	if err := saveChange(ctx, tx, value.ID, last, value.History[last]); err != nil {
		return order.Order{}, err
	}
	if err := tx.Commit(); err != nil {
		return order.Order{}, err
	}
	return value, nil
}
