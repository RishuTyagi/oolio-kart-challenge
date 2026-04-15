package usecase

import (
	"context"
	"fmt"
	"math"

	"github.com/oolio/food-order/internal/domain"
)

type OrderUsecase struct {
	orderRepo   domain.OrderRepository
	productRepo domain.ProductRepository
	coupon      domain.CouponValidator
}

func NewOrderUsecase(
	orderRepo domain.OrderRepository,
	productRepo domain.ProductRepository,
	coupon domain.CouponValidator,
) *OrderUsecase {
	return &OrderUsecase{
		orderRepo:   orderRepo,
		productRepo: productRepo,
		coupon:      coupon,
	}
}

func (u *OrderUsecase) Create(ctx context.Context, req domain.CreateOrderRequest) (*domain.CreateOrderResult, error) {
	if err := u.validateRequest(req); err != nil {
		return nil, err
	}

	// Validate the coupon code (if provided)
	var coupon *domain.Coupon
	if req.CouponCode != "" {
		var err error
		coupon, err = u.coupon.Validate(req.CouponCode)
		if err != nil {
			return nil, fmt.Errorf("validate coupon: %w", err)
		}
		if coupon == nil {
			return nil, domain.ErrInvalidCoupon
		}
	}

	// Merge items with the same product ID to simplify processing and ensure accurate subtotal calculation.
	merged := mergeItems(req.Items)

	productMap, products, err := u.resolveProducts(ctx, merged)
	if err != nil {
		return nil, err
	}

	subtotalCents := computeSubtotalCents(merged, productMap)
	var discountPct float64
	if coupon != nil {
		discountPct = coupon.DiscountPct
	}
	discountCents := computeDiscountCents(subtotalCents, discountPct)
	totalCents := subtotalCents - discountCents

	order := &domain.Order{
		Items:      merged,
		CouponCode: req.CouponCode,
		Subtotal:   float64(subtotalCents) / 100,
		Discount:   float64(discountCents) / 100,
		Total:      float64(totalCents) / 100,
	}

	if err := u.orderRepo.Save(ctx, order); err != nil {
		return nil, fmt.Errorf("save order: %w", err)
	}

	return &domain.CreateOrderResult{
		Order:    order,
		Products: products,
	}, nil
}

func (u *OrderUsecase) validateRequest(req domain.CreateOrderRequest) error {
	if len(req.Items) == 0 {
		return domain.ErrValidation("order must contain at least one item")
	}
	for _, item := range req.Items {
		if item.ProductID == "" {
			return domain.ErrValidation("productId is required for each item")
		}
		if item.Quantity <= 0 {
			return domain.ErrValidation(fmt.Sprintf("quantity for product %q must be greater than zero", item.ProductID))
		}
	}
	return nil
}

func (u *OrderUsecase) resolveProducts(
	ctx context.Context,
	items []domain.OrderItem,
) (map[string]domain.Product, []domain.Product, error) {
	productMap := make(map[string]domain.Product, len(items))
	products := make([]domain.Product, 0, len(items))

	for _, item := range items {
		if _, seen := productMap[item.ProductID]; seen {
			continue
		}
		p, err := u.productRepo.GetByID(ctx, item.ProductID)
		if err != nil {
			return nil, nil, fmt.Errorf("resolve product %q: %w", item.ProductID, err)
		}
		if p == nil {
			return nil, nil, domain.ErrNotFound(fmt.Sprintf("product %q not found", item.ProductID))
		}
		productMap[item.ProductID] = *p
		products = append(products, *p)
	}

	return productMap, products, nil
}

func computeSubtotalCents(items []domain.OrderItem, productMap map[string]domain.Product) int64 {
	var total int64
	for _, item := range items {
		p := productMap[item.ProductID]
		priceCents := int64(math.Round(p.Price * 100))
		total += priceCents * int64(item.Quantity)
	}
	return total
}

func computeDiscountCents(subtotalCents int64, pct float64) int64 {
	if pct == 0 {
		return 0
	}
	return int64(math.Round(float64(subtotalCents) * pct / 100))
}

func mergeItems(items []domain.OrderItem) []domain.OrderItem {
	seen := make(map[string]int)
	result := make([]domain.OrderItem, 0, len(items))

	for _, item := range items {
		if idx, ok := seen[item.ProductID]; ok {
			result[idx].Quantity += item.Quantity
		} else {
			seen[item.ProductID] = len(result)
			result = append(result, item)
		}
	}

	return result
}
