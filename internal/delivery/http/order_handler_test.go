package http_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/oolio/food-order/internal/domain"
	deliveryhttp "github.com/oolio/food-order/internal/delivery/http"
)

// ─── Fake OrderService ───────────────────────────────────────────────────────

type fakeOrderService struct {
	result *domain.CreateOrderResult
	err    error
}

func (f *fakeOrderService) Create(_ context.Context, _ domain.CreateOrderRequest) (*domain.CreateOrderResult, error) {
	return f.result, f.err
}

// ─── helpers ─────────────────────────────────────────────────────────────────

func newOrderRequest(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/order", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	return req
}

func decodeErrorBody(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(body, &m); err != nil {
		t.Fatalf("failed to decode error body: %v\nbody: %s", err, body)
	}
	return m
}

// ─── PlaceOrder tests ─────────────────────────────────────────────────────────

func TestPlaceOrder_Success(t *testing.T) {
	now := time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)
	svc := &fakeOrderService{
		result: &domain.CreateOrderResult{
			Order: &domain.Order{
				ID:         "order-1",
				Items:      []domain.OrderItem{{ProductID: "p01", Quantity: 2}},
				CouponCode: "HAPPYHRS",
				Subtotal:   20.00,
				Discount:   2.00,
				Total:      18.00,
				CreatedAt:  now,
			},
			Products: []domain.Product{{ID: "p01", Name: "Waffle", Price: 10.00}},
		},
	}
	handler := deliveryhttp.NewOrderHandler(svc)

	body := `{"items":[{"productId":"p01","quantity":2}],"couponCode":"HAPPYHRS"}`
	req := newOrderRequest(t, body)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d\nbody: %s", w.Code, http.StatusOK, w.Body)
	}

	var resp map[string]any
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp["id"] != "order-1" {
		t.Errorf("id = %v, want order-1", resp["id"])
	}
	if resp["couponCode"] != "HAPPYHRS" {
		t.Errorf("couponCode = %v, want HAPPYHRS", resp["couponCode"])
	}
	if resp["subtotal"] != 20.0 {
		t.Errorf("subtotal = %v, want 20.0", resp["subtotal"])
	}
	if resp["discount"] != 2.0 {
		t.Errorf("discount = %v, want 2.0", resp["discount"])
	}
	if resp["total"] != 18.0 {
		t.Errorf("total = %v, want 18.0", resp["total"])
	}
}

func TestPlaceOrder_MissingContentType(t *testing.T) {
	handler := deliveryhttp.NewOrderHandler(&fakeOrderService{})

	req := httptest.NewRequest(http.MethodPost, "/order", strings.NewReader(`{}`))
	// No Content-Type header.
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnsupportedMediaType)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "invalid_content_type" {
		t.Errorf("type = %v, want invalid_content_type", body["type"])
	}
}

func TestPlaceOrder_WrongContentType(t *testing.T) {
	handler := deliveryhttp.NewOrderHandler(&fakeOrderService{})

	req := httptest.NewRequest(http.MethodPost, "/order", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "text/plain")
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnsupportedMediaType)
	}
}

func TestPlaceOrder_InvalidJSON(t *testing.T) {
	handler := deliveryhttp.NewOrderHandler(&fakeOrderService{})

	req := newOrderRequest(t, `not-json`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusBadRequest)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "invalid_body" {
		t.Errorf("type = %v, want invalid_body", body["type"])
	}
}

func TestPlaceOrder_ValidationError(t *testing.T) {
	svc := &fakeOrderService{err: domain.ErrValidation("order must contain at least one item")}
	handler := deliveryhttp.NewOrderHandler(svc)

	req := newOrderRequest(t, `{"items":[]}`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnprocessableEntity)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "validation_error" {
		t.Errorf("type = %v, want validation_error", body["type"])
	}
}

func TestPlaceOrder_InvalidCoupon(t *testing.T) {
	svc := &fakeOrderService{err: domain.ErrInvalidCoupon}
	handler := deliveryhttp.NewOrderHandler(svc)

	req := newOrderRequest(t, `{"items":[{"productId":"p01","quantity":1}],"couponCode":"BADCODE1"}`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnprocessableEntity)
	}
}

func TestPlaceOrder_ProductNotFound(t *testing.T) {
	svc := &fakeOrderService{err: domain.ErrNotFound("product not found")}
	handler := deliveryhttp.NewOrderHandler(svc)

	req := newOrderRequest(t, `{"items":[{"productId":"bad","quantity":1}]}`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "not_found" {
		t.Errorf("type = %v, want not_found", body["type"])
	}
}

func TestPlaceOrder_InternalError(t *testing.T) {
	svc := &fakeOrderService{err: errors.New("unexpected db failure")}
	handler := deliveryhttp.NewOrderHandler(svc)

	req := newOrderRequest(t, `{"items":[{"productId":"p01","quantity":1}]}`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "internal_error" {
		t.Errorf("type = %v, want internal_error", body["type"])
	}
}

func TestPlaceOrder_NoCouponCodeOmittedFromResponse(t *testing.T) {
	svc := &fakeOrderService{
		result: &domain.CreateOrderResult{
			Order: &domain.Order{
				ID:        "order-2",
				Items:     []domain.OrderItem{{ProductID: "p01", Quantity: 1}},
				Subtotal:  10.00,
				Discount:  0,
				Total:     10.00,
				CreatedAt: time.Now(),
			},
			Products: []domain.Product{{ID: "p01", Name: "Waffle", Price: 10.00}},
		},
	}
	handler := deliveryhttp.NewOrderHandler(svc)

	req := newOrderRequest(t, `{"items":[{"productId":"p01","quantity":1}]}`)
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d\nbody: %s", w.Code, http.StatusOK, w.Body)
	}

	// couponCode should be omitted (omitempty) when empty.
	var raw map[string]json.RawMessage
	if err := json.NewDecoder(w.Body).Decode(&raw); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if _, exists := raw["couponCode"]; exists {
		t.Errorf("couponCode should be omitted when empty")
	}
}

func TestPlaceOrder_RequestBodyTooLarge(t *testing.T) {
	handler := deliveryhttp.NewOrderHandler(&fakeOrderService{})

	// Build a syntactically valid JSON body that exceeds 1 MB so the decoder
	// reads past the MaxBytesReader limit and returns *http.MaxBytesError.
	// A large JSON string value forces the decoder to read the whole thing.
	var buf bytes.Buffer
	buf.WriteString(`{"items":[{"productId":"`)
	buf.Write(bytes.Repeat([]byte("x"), 1<<20)) // 1 MB of content inside a string
	buf.WriteString(`","quantity":1}]}`)

	req := httptest.NewRequest(http.MethodPost, "/order", &buf)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	handler.PlaceOrder(w, req)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusRequestEntityTooLarge)
	}
}
