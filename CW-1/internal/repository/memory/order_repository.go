package memory

import (
	"context"
	"slices"
	"sync"

	"example.com/order-service/internal/order"
)

type OrderRepository struct {
	mu     sync.RWMutex
	items  []order.Order
	owners map[int64]string
	nextID int64
}

func NewOrderRepository() *OrderRepository {
	return &OrderRepository{
		items:  make([]order.Order, 0),
		nextID: 1,
		owners: make(map[int64]string),
	}
}

func copyOrder(value order.Order) order.Order {
	value.Items = slices.Clone(value.Items)
	value.History = slices.Clone(value.History)
	return value
}

func (r *OrderRepository) Create(ctx context.Context, value order.Order) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	value.ID = r.nextID
	r.nextID++
	r.owners[value.ID] = order.Owner(ctx)
	r.items = append(r.items, copyOrder(value))

	return value, nil
}

func (r *OrderRepository) GetByID(ctx context.Context, id int64) (order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	if id < 1 || id > int64(len(r.items)) || r.owners[id] != order.Owner(ctx) {
		return order.Order{}, order.ErrOrderNotFound
	}

	return copyOrder(r.items[id-1]), nil
}

func (r *OrderRepository) List(ctx context.Context) ([]order.Order, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	orders := make([]order.Order, 0, len(r.items))
	for _, value := range r.items {
		if r.owners[value.ID] == order.Owner(ctx) {
			orders = append(orders, copyOrder(value))
		}
	}

	return orders, nil
}

func (r *OrderRepository) Update(ctx context.Context, value order.Order, previous order.Status) (order.Order, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	if value.ID < 1 || value.ID > int64(len(r.items)) || r.owners[value.ID] != order.Owner(ctx) {
		return order.Order{}, order.ErrOrderNotFound
	}

	if r.items[value.ID-1].Status != previous {
		return order.Order{}, order.ErrInvalidStatusTransition
	}
	r.items[value.ID-1] = copyOrder(value)
	return value, nil
}
