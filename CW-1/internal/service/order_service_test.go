package service_test

import (
	"context"
	"math"
	"testing"

	"example.com/order-service/internal/order"
	"example.com/order-service/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeRepository struct {
	orders []order.Order
}

func (r *fakeRepository) Create(_ context.Context, value order.Order) (order.Order, error) {
	value.ID = int64(len(r.orders) + 1)
	r.orders = append(r.orders, value)
	return value, nil
}

func (r *fakeRepository) GetByID(_ context.Context, id int64) (order.Order, error) {
	for _, value := range r.orders {
		if value.ID == id {
			return value, nil
		}
	}
	return order.Order{}, order.ErrOrderNotFound
}

func (r *fakeRepository) List(_ context.Context) ([]order.Order, error) {
	return r.orders, nil
}

func (r *fakeRepository) Update(_ context.Context, value order.Order, _ order.Status) (order.Order, error) {
	r.orders[value.ID-1] = value
	return value, nil
}

func TestCreate(t *testing.T) {
	t.Parallel()

	item := order.Item{Name: "Mouse", Quantity: 2, Price: 100}
	tests := []struct {
		name    string
		items   []order.Item
		want    int64
		wantErr error
	}{
		{name: "one item", items: []order.Item{item}, want: 200},
		{name: "multiple items", items: []order.Item{item, {Name: "Keyboard", Quantity: 3, Price: 250}}, want: 950},
		{name: "no items", wantErr: order.ErrInvalidOrder},
		{name: "empty name", items: []order.Item{{Quantity: 1, Price: 100}}, wantErr: order.ErrInvalidOrder},
		{name: "blank name", items: []order.Item{item, {Name: "  ", Quantity: 1, Price: 100}}, wantErr: order.ErrInvalidOrder},
		{name: "zero quantity", items: []order.Item{{Name: "Mouse", Quantity: 0, Price: 100}}, wantErr: order.ErrInvalidOrder},
		{name: "negative quantity", items: []order.Item{{Name: "Mouse", Quantity: -1, Price: 100}}, wantErr: order.ErrInvalidOrder},
		{name: "zero price", items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 0}}, wantErr: order.ErrInvalidOrder},
		{name: "negative price", items: []order.Item{{Name: "Mouse", Quantity: 1, Price: -1}}, wantErr: order.ErrInvalidOrder},
		{name: "total overflow", items: []order.Item{item, {Name: "Keyboard", Quantity: 1, Price: math.MaxInt64}}, wantErr: order.ErrInvalidOrder},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			repo := &fakeRepository{}
			s := service.NewOrderService(repo)
			got, err := s.Create(context.Background(), order.CreateOrderInput{Items: tt.items})

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Empty(t, repo.orders)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, int64(1), got.ID)
			assert.Equal(t, tt.items, got.Items)
			assert.Equal(t, tt.want, got.TotalPrice)
			assert.Equal(t, order.StatusNew, got.Status)
			assert.False(t, got.CreatedAt.IsZero())
			assert.Equal(t, []order.StatusChange{{Status: order.StatusNew, ChangedAt: got.CreatedAt}}, got.History)
			assert.Equal(t, []order.Order{got}, repo.orders)
		})
	}
}

func TestGetByIDAndList(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := service.NewOrderService(&fakeRepository{})
	orders, err := s.List(ctx)
	require.NoError(t, err)
	assert.Empty(t, orders)

	in := order.CreateOrderInput{Items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 100}}}
	first, err := s.Create(ctx, in)
	require.NoError(t, err)
	second, err := s.Create(ctx, in)
	require.NoError(t, err)

	got, err := s.GetByID(ctx, second.ID)
	require.NoError(t, err)
	assert.Equal(t, second, got)

	orders, err = s.List(ctx)
	require.NoError(t, err)
	assert.Equal(t, []order.Order{first, second}, orders)

	_, err = s.GetByID(ctx, 3)
	assert.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.History(ctx, 3)
	assert.ErrorIs(t, err, order.ErrOrderNotFound)
	_, err = s.UpdateStatus(ctx, 3, order.StatusProcessing)
	assert.ErrorIs(t, err, order.ErrOrderNotFound)
}

func TestUpdateStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		from    order.Status
		to      order.Status
		wantErr error
	}{
		{name: "start", from: order.StatusNew, to: order.StatusProcessing},
		{name: "cancel new", from: order.StatusNew, to: order.StatusCancelled},
		{name: "finish", from: order.StatusProcessing, to: order.StatusCompleted},
		{name: "cancel processing", from: order.StatusProcessing, to: order.StatusCancelled},
		{name: "skip processing", from: order.StatusNew, to: order.StatusCompleted, wantErr: order.ErrInvalidStatusTransition},
		{name: "same status", from: order.StatusNew, to: order.StatusNew, wantErr: order.ErrInvalidStatusTransition},
		{name: "back to new", from: order.StatusProcessing, to: order.StatusNew, wantErr: order.ErrInvalidStatusTransition},
		{name: "cancel completed", from: order.StatusCompleted, to: order.StatusCancelled, wantErr: order.ErrInvalidStatusTransition},
		{name: "restart cancelled", from: order.StatusCancelled, to: order.StatusProcessing, wantErr: order.ErrInvalidStatusTransition},
		{name: "unknown status", from: order.StatusNew, to: "paid", wantErr: order.ErrInvalidStatus},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			initial := order.Order{ID: 1, Status: tt.from, History: []order.StatusChange{{Status: tt.from}}}
			repo := &fakeRepository{orders: []order.Order{initial}}
			s := service.NewOrderService(repo)
			got, err := s.UpdateStatus(context.Background(), 1, tt.to)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Equal(t, initial, repo.orders[0])
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.to, got.Status)
			assert.Equal(t, got, repo.orders[0])
			require.Len(t, got.History, 2)
			assert.Equal(t, tt.to, got.History[1].Status)
		})
	}
}

func TestHistory(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	s := service.NewOrderService(&fakeRepository{})
	in := order.CreateOrderInput{Items: []order.Item{{Name: "Mouse", Quantity: 1, Price: 100}}}
	value, err := s.Create(ctx, in)
	require.NoError(t, err)
	_, err = s.UpdateStatus(ctx, value.ID, order.StatusProcessing)
	require.NoError(t, err)
	_, err = s.UpdateStatus(ctx, value.ID, order.StatusCompleted)
	require.NoError(t, err)

	history, err := s.History(ctx, value.ID)
	require.NoError(t, err)
	require.Len(t, history, 3)
	assert.Equal(t, order.StatusNew, history[0].Status)
	assert.Equal(t, order.StatusProcessing, history[1].Status)
	assert.Equal(t, order.StatusCompleted, history[2].Status)
	for i := 1; i < len(history); i++ {
		assert.False(t, history[i].ChangedAt.Before(history[i-1].ChangedAt))
	}
}
