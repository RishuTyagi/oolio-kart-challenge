package http

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/oolio/food-order/internal/domain"
)

// ProductService is the narrow interface the handler requires.
// Defined here (delivery layer) so the handler never imports a concrete usecase type.
type ProductService interface {
	GetAll(ctx context.Context) ([]domain.Product, error)
	GetByID(ctx context.Context, id string) (*domain.Product, error)
}

type ProductHandler struct {
	uc ProductService
}

func NewProductHandler(uc ProductService) *ProductHandler {
	return &ProductHandler{uc: uc}
}

func (h *ProductHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	products, err := h.uc.GetAll(r.Context())
	if err != nil {
		handleUsecaseError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, products)
}

func (h *ProductHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "productId")

	// The spec says productId must be a valid integer format.
	// We validate this without converting — the DB stores ids as varchar,
	// but we reject obviously non-numeric values early.
	if !isNumericID(id) {
		writeError(w, http.StatusBadRequest, "invalid_id", "productId must be a valid integer")
		return
	}

	product, err := h.uc.GetByID(r.Context(), id)
	if err != nil {
		handleUsecaseError(w, err)
		return
	}
	if product == nil {
		writeError(w, http.StatusNotFound, "not_found", "product not found")
		return
	}

	writeJSON(w, http.StatusOK, product)
}

// isNumericID returns true if s is a non-empty string of ASCII digits.
func isNumericID(s string) bool {
	if s == "" {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}
