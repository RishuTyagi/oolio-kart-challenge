package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/oolio/food-order/internal/domain"
)

// OrderService is the narrow interface the handler requires.
type OrderService interface {
	Create(ctx context.Context, req domain.CreateOrderRequest) (*domain.CreateOrderResult, error)
}

type OrderHandler struct {
	uc OrderService
}

func NewOrderHandler(uc OrderService) *OrderHandler {
	return &OrderHandler{uc: uc}
}

type placeOrderRequest struct {
	Items      []orderItemRequest `json:"items"`
	CouponCode string             `json:"couponCode,omitempty"`
}

type orderItemRequest struct {
	ProductID string `json:"productId"`
	Quantity  int    `json:"quantity"`
}

// orderResponse is the delivery-layer DTO for POST /order.
// It combines the persisted Order with the resolved Products required by the spec.
type orderResponse struct {
	ID         string             `json:"id"`
	Items      []domain.OrderItem `json:"items"`
	Products   []domain.Product   `json:"products"`
	CouponCode string             `json:"couponCode,omitempty"`
	Subtotal   float64            `json:"subtotal"`
	Discount   float64            `json:"discount"`
	Total      float64            `json:"total"`
	CreatedAt  time.Time          `json:"createdAt"`
}

func (h *OrderHandler) PlaceOrder(w http.ResponseWriter, r *http.Request) {
	if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		writeError(w, http.StatusUnsupportedMediaType, "invalid_content_type", "Content-Type must be application/json")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // 1 MB cap

	var req placeOrderRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large", "request body must not exceed 1 MB")
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_body", "request body must be valid JSON")
		return
	}

	items := make([]domain.OrderItem, len(req.Items))
	for i, item := range req.Items {
		items[i] = domain.OrderItem{
			ProductID: item.ProductID,
			Quantity:  item.Quantity,
		}
	}

	result, err := h.uc.Create(r.Context(), domain.CreateOrderRequest{
		Items:      items,
		CouponCode: req.CouponCode,
	})
	if err != nil {
		handleUsecaseError(w, err)
		return
	}

	resp := orderResponse{
		ID:         result.Order.ID,
		Items:      result.Order.Items,
		Products:   result.Products,
		CouponCode: result.Order.CouponCode,
		Subtotal:   result.Order.Subtotal,
		Discount:   result.Order.Discount,
		Total:      result.Order.Total,
		CreatedAt:  result.Order.CreatedAt,
	}

	writeJSON(w, http.StatusOK, resp)
}
