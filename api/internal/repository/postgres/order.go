package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/oolio/food-order/internal/domain"
)

type OrderRepository struct {
	pool *pgxpool.Pool
}

func NewOrderRepository(pool *pgxpool.Pool) *OrderRepository {
	return &OrderRepository{pool: pool}
}

// Save persists the order and its items in a single transaction.
func (r *OrderRepository) Save(ctx context.Context, order *domain.Order) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck — rollback on any error path

	var couponCode *string
	if order.CouponCode != "" {
		couponCode = &order.CouponCode
	}

	err = tx.QueryRow(ctx, `
		INSERT INTO orders (coupon_code, subtotal, discount, total)
		VALUES ($1, $2, $3, $4)
		RETURNING id, created_at
	`, couponCode, order.Subtotal, order.Discount, order.Total).
		Scan(&order.ID, &order.CreatedAt)
	if err != nil {
		return fmt.Errorf("insert order: %w", err)
	}

	for _, item := range order.Items {
		_, err = tx.Exec(ctx, `
			INSERT INTO order_items (order_id, product_id, quantity)
			VALUES ($1, $2, $3)
		`, order.ID, item.ProductID, item.Quantity)
		if err != nil {
			return fmt.Errorf("insert order_item (product=%s): %w", item.ProductID, err)
		}
	}

	return tx.Commit(ctx)
}

