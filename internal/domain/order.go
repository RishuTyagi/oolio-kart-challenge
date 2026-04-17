package domain

import (
	"context"
	"time"
)

type OrderItem struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

type Order struct {
	ID         string
	Items      []OrderItem
	CouponCode string
	Subtotal   float64
	Discount   float64
	Total      float64
	CreatedAt  time.Time
}

// CreateOrderResult is the value returned by the order creation use case.
// Products holds the resolved product details required for the API response;
// they do not belong on the Order domain entity itself.
type CreateOrderResult struct {
	Order    *Order
	Products []Product
}

type CreateOrderRequest struct {
	Items      []OrderItem
	CouponCode string
}

type OrderRepository interface {
	Save(ctx context.Context, order *Order) error
}
