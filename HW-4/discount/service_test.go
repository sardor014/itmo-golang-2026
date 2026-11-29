package discount

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidatePercent(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		percent int
		wantErr error
	}{
		{name: "zero is valid", percent: 0},
		{name: "ten is valid", percent: 10},
		{name: "hundred is valid", percent: 100},
		{name: "minus one is invalid", percent: -1, wantErr: ErrInvalidPercent},
		{name: "hundred one is invalid", percent: 101, wantErr: ErrInvalidPercent},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := ValidatePercent(tt.percent)

			if tt.wantErr != nil {
				assert.ErrorIs(t, err, tt.wantErr)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestApply(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		price   int
		percent int
		want    int
		wantErr error
	}{
		{name: "regular discount", price: 1000, percent: 15, want: 850},
		{name: "rounds down to whole units", price: 99, percent: 10, want: 89},
		{name: "zero percent keeps price", price: 1000, percent: 0, want: 1000},
		{name: "hundred percent makes it free", price: 1000, percent: 100, want: 0},
		{name: "zero price", price: 0, percent: 50, want: 0},
		{name: "negative price", price: -1, percent: 10, wantErr: ErrNegativePrice},
		{name: "percent below zero", price: 1000, percent: -1, wantErr: ErrInvalidPercent},
		{name: "percent above hundred", price: 1000, percent: 101, wantErr: ErrInvalidPercent},
		{name: "negative price checked before percent", price: -1, percent: 101, wantErr: ErrNegativePrice},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Apply(tt.price, tt.percent)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestFinalPrice(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		items   []Item
		want    int
		wantErr error
	}{
		{name: "nil list", items: nil, want: 0},
		{name: "empty list", items: []Item{}, want: 0},
		{
			name:  "single item",
			items: []Item{{Price: 500, DiscountPercent: 20}},
			want:  400,
		},
		{
			name: "several valid items",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 200, DiscountPercent: 0},
				{Price: 300, DiscountPercent: 100},
				{Price: 99, DiscountPercent: 50},
			},
			want: 900 + 200 + 0 + 49,
		},
		{
			name: "item with invalid price",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: -5, DiscountPercent: 10},
			},
			wantErr: ErrNegativePrice,
		},
		{
			name: "item with invalid discount",
			items: []Item{
				{Price: 1000, DiscountPercent: 10},
				{Price: 500, DiscountPercent: 150},
			},
			wantErr: ErrInvalidPercent,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := FinalPrice(tt.items)

			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
				assert.Zero(t, got)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}
