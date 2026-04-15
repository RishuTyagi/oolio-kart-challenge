package http

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/oolio/food-order/internal/delivery/http/middleware"
)

func NewRouter(product *ProductHandler, order *OrderHandler, apiKeys []string) http.Handler {
	r := chi.NewRouter()

	// Global middleware
	r.Use(chimiddleware.RequestID)
	r.Use(chimiddleware.RealIP)
	r.Use(chimiddleware.Logger)
	r.Use(middleware.Recoverer)

	// Health check — unauthenticated, used by load-balancers and k8s probes
	r.Get("/health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	})

	// Product routes — public
	r.Get("/product", product.ListProducts)
	r.Get("/product/{productId}", product.GetProduct)

	// Order routes — require API key
	r.Group(func(r chi.Router) {
		r.Use(middleware.APIKeyAuth(apiKeys))
		r.Post("/order", order.PlaceOrder)
	})

	return r
}
