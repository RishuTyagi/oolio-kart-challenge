package middleware

import (
	"net/http"
)

// APIKeyAuth returns middleware that validates the api_key header against
// the provided set of allowed keys.
func APIKeyAuth(validKeys []string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(validKeys))
	for _, k := range validKeys {
		allowed[k] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := r.Header.Get("api_key")
			if _, ok := allowed[key]; !ok {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusUnauthorized)
				_, _ = w.Write([]byte(`{"code":"unauthorized","message":"valid api_key header is required"}`))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}
