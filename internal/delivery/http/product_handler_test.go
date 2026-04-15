package http_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/oolio/food-order/internal/domain"
	deliveryhttp "github.com/oolio/food-order/internal/delivery/http"
)

// ─── Fake ProductService ─────────────────────────────────────────────────────

type fakeProductService struct {
	products []domain.Product
	byID     map[string]*domain.Product
	err      error
}

func (f *fakeProductService) GetAll(_ context.Context) ([]domain.Product, error) {
	return f.products, f.err
}

func (f *fakeProductService) GetByID(_ context.Context, id string) (*domain.Product, error) {
	if f.err != nil {
		return nil, f.err
	}
	if f.byID != nil {
		p, ok := f.byID[id]
		if !ok {
			return nil, nil
		}
		return p, nil
	}
	return nil, nil
}

// withChiParam injects a chi URL parameter so handlers can call chi.URLParam.
func withChiParam(r *http.Request, key, value string) *http.Request {
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add(key, value)
	return r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
}

// ─── ListProducts ─────────────────────────────────────────────────────────────

func TestListProducts_ReturnsAll(t *testing.T) {
	products := []domain.Product{
		{ID: "1", Name: "Waffle", Category: "Waffle", Price: 6.50},
		{ID: "2", Name: "Creme Brulee", Category: "Creme Brulee", Price: 7.00},
	}
	svc := &fakeProductService{products: products}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product", nil)
	w := httptest.NewRecorder()
	handler.ListProducts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d\nbody: %s", w.Code, http.StatusOK, w.Body)
	}

	var got []domain.Product
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d products, want 2", len(got))
	}
}

func TestListProducts_EmptySlice(t *testing.T) {
	svc := &fakeProductService{products: []domain.Product{}}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product", nil)
	w := httptest.NewRecorder()
	handler.ListProducts(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
	var got []domain.Product
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty slice, got %v", got)
	}
}

func TestListProducts_ServiceError(t *testing.T) {
	svc := &fakeProductService{err: errors.New("db failure")}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product", nil)
	w := httptest.NewRecorder()
	handler.ListProducts(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// ─── GetProduct ──────────────────────────────────────────────────────────────

func TestGetProduct_Found(t *testing.T) {
	p := domain.Product{ID: "1", Name: "Waffle", Price: 6.50}
	svc := &fakeProductService{
		byID: map[string]*domain.Product{"1": &p},
	}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product/1", nil)
	req = withChiParam(req, "productId", "1")
	w := httptest.NewRecorder()
	handler.GetProduct(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d\nbody: %s", w.Code, http.StatusOK, w.Body)
	}
	var got domain.Product
	if err := json.NewDecoder(w.Body).Decode(&got); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if got.ID != "1" {
		t.Errorf("ID = %q, want %q", got.ID, "1")
	}
}

func TestGetProduct_NotFound(t *testing.T) {
	svc := &fakeProductService{byID: map[string]*domain.Product{}}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product/99", nil)
	req = withChiParam(req, "productId", "99")
	w := httptest.NewRecorder()
	handler.GetProduct(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusNotFound)
	}
	body := decodeErrorBody(t, w.Body.Bytes())
	if body["type"] != "not_found" {
		t.Errorf("type = %v, want not_found", body["type"])
	}
}

func TestGetProduct_NonNumericID(t *testing.T) {
	svc := &fakeProductService{}
	handler := deliveryhttp.NewProductHandler(svc)

	for _, id := range []string{"abc", "1a", "p01", ""} {
		req := httptest.NewRequest(http.MethodGet, "/product/"+id, nil)
		req = withChiParam(req, "productId", id)
		w := httptest.NewRecorder()
		handler.GetProduct(w, req)

		if w.Code != http.StatusBadRequest {
			t.Errorf("id=%q: status = %d, want %d", id, w.Code, http.StatusBadRequest)
		}
		body := decodeErrorBody(t, w.Body.Bytes())
		if body["type"] != "invalid_id" {
			t.Errorf("id=%q: type = %v, want invalid_id", id, body["type"])
		}
	}
}

func TestGetProduct_NumericID_Accepted(t *testing.T) {
	p := domain.Product{ID: "42", Name: "Macaron", Price: 8.00}
	svc := &fakeProductService{
		byID: map[string]*domain.Product{"42": &p},
	}
	handler := deliveryhttp.NewProductHandler(svc)

	for _, id := range []string{"0", "1", "42", "9999"} {
		req := httptest.NewRequest(http.MethodGet, "/product/"+id, nil)
		req = withChiParam(req, "productId", id)
		w := httptest.NewRecorder()
		handler.GetProduct(w, req)

		// We only check that it's NOT a 400 (numeric IDs pass validation).
		if w.Code == http.StatusBadRequest {
			t.Errorf("id=%q: got 400, numeric id should pass validation", id)
		}
	}
}

func TestGetProduct_ServiceError(t *testing.T) {
	svc := &fakeProductService{err: errors.New("db failure")}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product/1", nil)
	req = withChiParam(req, "productId", "1")
	w := httptest.NewRecorder()
	handler.GetProduct(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusInternalServerError)
	}
}

// ─── isNumericID (via handler behaviour) ─────────────────────────────────────

func TestGetProduct_LeadingZeroIsNumeric(t *testing.T) {
	// "007" is all digits — passes validation (product may or may not exist).
	svc := &fakeProductService{byID: map[string]*domain.Product{}}
	handler := deliveryhttp.NewProductHandler(svc)

	req := httptest.NewRequest(http.MethodGet, "/product/007", nil)
	req = withChiParam(req, "productId", "007")
	w := httptest.NewRecorder()
	handler.GetProduct(w, req)

	// Should reach the service (not rejected as invalid_id) → 404 not found.
	if w.Code == http.StatusBadRequest {
		t.Errorf("'007' should be accepted as numeric id, got 400")
	}
}
