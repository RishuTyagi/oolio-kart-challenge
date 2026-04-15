package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/oolio/food-order/internal/domain"
)

// ─── Fakes ───────────────────────────────────────────────────────────────────

type fakeProductRepo struct {
	products map[string]domain.Product
	err      error
}

func (f *fakeProductRepo) GetAll(_ context.Context) ([]domain.Product, error) {
	if f.err != nil {
		return nil, f.err
	}
	out := make([]domain.Product, 0, len(f.products))
	for _, p := range f.products {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeProductRepo) GetByID(_ context.Context, id string) (*domain.Product, error) {
	if f.err != nil {
		return nil, f.err
	}
	p, ok := f.products[id]
	if !ok {
		return nil, nil
	}
	return &p, nil
}

type fakeOrderRepo struct {
	savedOrders []*domain.Order
	err         error
}

func (f *fakeOrderRepo) Save(_ context.Context, order *domain.Order) error {
	if f.err != nil {
		return f.err
	}
	order.ID = "test-order-id"
	f.savedOrders = append(f.savedOrders, order)
	return nil
}

type fakeCouponValidator struct {
	coupon *domain.Coupon
	err    error
}

func (f *fakeCouponValidator) Validate(_ string) (*domain.Coupon, error) {
	return f.coupon, f.err
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func makeProducts() map[string]domain.Product {
	return map[string]domain.Product{
		"p01": {ID: "p01", Name: "Waffle", Price: 10.00},
		"p02": {ID: "p02", Name: "Creme Brulee", Price: 7.00},
	}
}

// ─── mergeItems ──────────────────────────────────────────────────────────────

func TestMergeItems(t *testing.T) {
	tests := []struct {
		name  string
		input []domain.OrderItem
		want  []domain.OrderItem
	}{
		{
			name: "no duplicates",
			input: []domain.OrderItem{
				{ProductID: "p01", Quantity: 2},
				{ProductID: "p02", Quantity: 1},
			},
			want: []domain.OrderItem{
				{ProductID: "p01", Quantity: 2},
				{ProductID: "p02", Quantity: 1},
			},
		},
		{
			name: "duplicates merged",
			input: []domain.OrderItem{
				{ProductID: "p01", Quantity: 1},
				{ProductID: "p02", Quantity: 3},
				{ProductID: "p01", Quantity: 2},
			},
			want: []domain.OrderItem{
				{ProductID: "p01", Quantity: 3},
				{ProductID: "p02", Quantity: 3},
			},
		},
		{
			name:  "single item",
			input: []domain.OrderItem{{ProductID: "p01", Quantity: 5}},
			want:  []domain.OrderItem{{ProductID: "p01", Quantity: 5}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mergeItems(tt.input)
			if len(got) != len(tt.want) {
				t.Fatalf("len = %d, want %d", len(got), len(tt.want))
			}
			// Build map for order-independent comparison.
			gotMap := make(map[string]int)
			for _, item := range got {
				gotMap[item.ProductID] = item.Quantity
			}
			for _, w := range tt.want {
				if gotMap[w.ProductID] != w.Quantity {
					t.Errorf("product %q: quantity = %d, want %d", w.ProductID, gotMap[w.ProductID], w.Quantity)
				}
			}
		})
	}
}

// ─── computeSubtotalCents ────────────────────────────────────────────────────

func TestComputeSubtotalCents(t *testing.T) {
	products := map[string]domain.Product{
		"p01": {Price: 10.00},
		"p02": {Price: 7.50},
	}

	tests := []struct {
		name  string
		items []domain.OrderItem
		want  int64 // cents
	}{
		{
			name:  "single item qty 1",
			items: []domain.OrderItem{{ProductID: "p01", Quantity: 1}},
			want:  1000,
		},
		{
			name:  "single item qty 3",
			items: []domain.OrderItem{{ProductID: "p01", Quantity: 3}},
			want:  3000,
		},
		{
			name: "multiple items",
			items: []domain.OrderItem{
				{ProductID: "p01", Quantity: 2},
				{ProductID: "p02", Quantity: 4},
			},
			want: 2*1000 + 4*750, // 2000 + 3000 = 5000
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeSubtotalCents(tt.items, products)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// ─── computeDiscountCents ────────────────────────────────────────────────────

func TestComputeDiscountCents(t *testing.T) {
	tests := []struct {
		name          string
		subtotalCents int64
		pct           float64
		want          int64
	}{
		{"zero pct = no discount", 1000, 0, 0},
		{"10% of 1000 cents", 1000, 10, 100},
		{"50% of 1000 cents", 1000, 50, 500},
		{"10% of 333 cents rounds correctly", 333, 10, 33},
		{"100% full discount", 500, 100, 500},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := computeDiscountCents(tt.subtotalCents, tt.pct)
			if got != tt.want {
				t.Errorf("got %d, want %d", got, tt.want)
			}
		})
	}
}

// ─── validateRequest ─────────────────────────────────────────────────────────

func TestValidateRequest(t *testing.T) {
	uc := &OrderUsecase{}

	tests := []struct {
		name    string
		req     domain.CreateOrderRequest
		wantErr bool
	}{
		{
			name: "valid request",
			req: domain.CreateOrderRequest{
				Items: []domain.OrderItem{{ProductID: "p01", Quantity: 2}},
			},
		},
		{
			name:    "empty items",
			req:     domain.CreateOrderRequest{Items: []domain.OrderItem{}},
			wantErr: true,
		},
		{
			name: "zero quantity",
			req: domain.CreateOrderRequest{
				Items: []domain.OrderItem{{ProductID: "p01", Quantity: 0}},
			},
			wantErr: true,
		},
		{
			name: "negative quantity",
			req: domain.CreateOrderRequest{
				Items: []domain.OrderItem{{ProductID: "p01", Quantity: -1}},
			},
			wantErr: true,
		},
		{
			name: "missing productId",
			req: domain.CreateOrderRequest{
				Items: []domain.OrderItem{{ProductID: "", Quantity: 1}},
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := uc.validateRequest(tt.req)
			if (err != nil) != tt.wantErr {
				t.Errorf("err = %v, wantErr = %v", err, tt.wantErr)
			}
		})
	}
}

// ─── Create ──────────────────────────────────────────────────────────────────

func TestCreate_NoCoupon(t *testing.T) {
	orderRepo := &fakeOrderRepo{}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{}

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	result, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items: []domain.OrderItem{
			{ProductID: "p01", Quantity: 2},
			{ProductID: "p02", Quantity: 1},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 2×10 + 1×7 = 27.00, no discount
	if result.Order.Subtotal != 27.00 {
		t.Errorf("Subtotal = %.2f, want 27.00", result.Order.Subtotal)
	}
	if result.Order.Discount != 0 {
		t.Errorf("Discount = %.2f, want 0", result.Order.Discount)
	}
	if result.Order.Total != 27.00 {
		t.Errorf("Total = %.2f, want 27.00", result.Order.Total)
	}
	if len(orderRepo.savedOrders) != 1 {
		t.Fatalf("expected 1 saved order, got %d", len(orderRepo.savedOrders))
	}
}

func TestCreate_WithValidCoupon(t *testing.T) {
	orderRepo := &fakeOrderRepo{}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{
		coupon: &domain.Coupon{Code: "HAPPYHRS", DiscountPct: 10},
	}

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	result, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items:      []domain.OrderItem{{ProductID: "p01", Quantity: 2}},
		CouponCode: "HAPPYHRS",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// 2×10 = 20.00; 10% discount = 2.00; total = 18.00
	if result.Order.Subtotal != 20.00 {
		t.Errorf("Subtotal = %.2f, want 20.00", result.Order.Subtotal)
	}
	if result.Order.Discount != 2.00 {
		t.Errorf("Discount = %.2f, want 2.00", result.Order.Discount)
	}
	if result.Order.Total != 18.00 {
		t.Errorf("Total = %.2f, want 18.00", result.Order.Total)
	}
	if result.Order.CouponCode != "HAPPYHRS" {
		t.Errorf("CouponCode = %q, want %q", result.Order.CouponCode, "HAPPYHRS")
	}
}

func TestCreate_InvalidCoupon(t *testing.T) {
	orderRepo := &fakeOrderRepo{}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{coupon: nil} // nil = not valid

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	_, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items:      []domain.OrderItem{{ProductID: "p01", Quantity: 1}},
		CouponCode: "BADCODE1",
	})
	if err == nil {
		t.Fatal("expected error for invalid coupon")
	}
	if !errors.Is(err, domain.ErrInvalidCoupon) {
		t.Errorf("err = %v, want ErrInvalidCoupon", err)
	}
}

func TestCreate_ProductNotFound(t *testing.T) {
	orderRepo := &fakeOrderRepo{}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{}

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	_, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items: []domain.OrderItem{{ProductID: "nonexistent", Quantity: 1}},
	})
	if err == nil {
		t.Fatal("expected error for missing product")
	}
	var notFound domain.ErrNotFound
	if !errors.As(err, &notFound) {
		t.Errorf("err = %v, want ErrNotFound", err)
	}
}

func TestCreate_DuplicateItemsMerged(t *testing.T) {
	orderRepo := &fakeOrderRepo{}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{}

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	result, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items: []domain.OrderItem{
			{ProductID: "p01", Quantity: 1},
			{ProductID: "p01", Quantity: 2}, // duplicate
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Merged: 3×10 = 30.00
	if result.Order.Subtotal != 30.00 {
		t.Errorf("Subtotal = %.2f, want 30.00 (merged quantities)", result.Order.Subtotal)
	}
	if len(result.Order.Items) != 1 {
		t.Errorf("expected 1 merged item, got %d", len(result.Order.Items))
	}
	if result.Order.Items[0].Quantity != 3 {
		t.Errorf("merged quantity = %d, want 3", result.Order.Items[0].Quantity)
	}
}

func TestCreate_EmptyItems(t *testing.T) {
	uc := NewOrderUsecase(&fakeOrderRepo{}, &fakeProductRepo{}, &fakeCouponValidator{})

	_, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items: []domain.OrderItem{},
	})
	if err == nil {
		t.Fatal("expected error for empty items")
	}
	var validation domain.ErrValidation
	if !errors.As(err, &validation) {
		t.Errorf("err = %v, want ErrValidation", err)
	}
}

func TestCreate_RepoError(t *testing.T) {
	repoErr := errors.New("db down")
	orderRepo := &fakeOrderRepo{err: repoErr}
	productRepo := &fakeProductRepo{products: makeProducts()}
	couponValidator := &fakeCouponValidator{}

	uc := NewOrderUsecase(orderRepo, productRepo, couponValidator)

	_, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items: []domain.OrderItem{{ProductID: "p01", Quantity: 1}},
	})
	if err == nil {
		t.Fatal("expected error when repo fails")
	}
	if !errors.Is(err, repoErr) {
		t.Errorf("err = %v, want wrapping %v", err, repoErr)
	}
}

func TestCreate_CouponValidatorError(t *testing.T) {
	infraErr := errors.New("redis unavailable")
	couponValidator := &fakeCouponValidator{err: infraErr}

	uc := NewOrderUsecase(&fakeOrderRepo{}, &fakeProductRepo{products: makeProducts()}, couponValidator)

	_, err := uc.Create(context.Background(), domain.CreateOrderRequest{
		Items:      []domain.OrderItem{{ProductID: "p01", Quantity: 1}},
		CouponCode: "HAPPYHRS",
	})
	if err == nil {
		t.Fatal("expected error when coupon validator fails")
	}
	if !errors.Is(err, infraErr) {
		t.Errorf("err = %v, want wrapping %v", err, infraErr)
	}
}
