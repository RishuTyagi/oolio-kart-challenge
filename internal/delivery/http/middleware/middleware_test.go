package middleware_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/oolio/food-order/internal/delivery/http/middleware"
)

// okHandler is a trivial next handler that writes 200 OK.
var okHandler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
})

// ─── APIKeyAuth ───────────────────────────────────────────────────────────────

func TestAPIKeyAuth_ValidKey(t *testing.T) {
	h := middleware.APIKeyAuth([]string{"secret-key"})(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("api_key", "secret-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestAPIKeyAuth_InvalidKey(t *testing.T) {
	h := middleware.APIKeyAuth([]string{"secret-key"})(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("api_key", "wrong-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAPIKeyAuth_MissingKey(t *testing.T) {
	h := middleware.APIKeyAuth([]string{"secret-key"})(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusUnauthorized)
	}
}

func TestAPIKeyAuth_MultipleKeys(t *testing.T) {
	h := middleware.APIKeyAuth([]string{"key-a", "key-b", "key-c"})(okHandler)

	for _, key := range []string{"key-a", "key-b", "key-c"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("api_key", key)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)

		if w.Code != http.StatusOK {
			t.Errorf("key %q: status = %d, want %d", key, w.Code, http.StatusOK)
		}
	}
}

func TestAPIKeyAuth_EmptyKeyList_RejectsAll(t *testing.T) {
	h := middleware.APIKeyAuth(nil)(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("api_key", "any-key")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d with empty key list", w.Code, http.StatusUnauthorized)
	}
}

func TestAPIKeyAuth_ResponseBody(t *testing.T) {
	h := middleware.APIKeyAuth([]string{"key"})(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	ct := w.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
	body := w.Body.String()
	if len(body) == 0 {
		t.Error("expected non-empty JSON body on 401")
	}
}

func TestAPIKeyAuth_NextNotCalledOnInvalidKey(t *testing.T) {
	called := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	})
	h := middleware.APIKeyAuth([]string{"secret"})(next)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("api_key", "wrong")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if called {
		t.Error("next handler should not be called when key is invalid")
	}
}

// ─── Recoverer ────────────────────────────────────────────────────────────────

func TestRecoverer_NoPanic(t *testing.T) {
	h := middleware.Recoverer(okHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", w.Code, http.StatusOK)
	}
}

func TestRecoverer_CatchesPanic(t *testing.T) {
	panicHandler := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		panic("something went very wrong")
	})
	h := middleware.Recoverer(panicHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()

	// Should not propagate the panic.
	h.ServeHTTP(w, req)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d after panic", w.Code, http.StatusInternalServerError)
	}
}

func TestRecoverer_PanicResponseIsJSON(t *testing.T) {
	panicHandler := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic("oops")
	})
	h := middleware.Recoverer(panicHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	ct := w.Header().Get("Content-Type")
	if ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

func TestRecoverer_PanicWithNilValue(t *testing.T) {
	panicHandler := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		panic(nil)
	})
	h := middleware.Recoverer(panicHandler)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)

	// panic(nil) is still a panic — recoverer must handle it.
	if w.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d for panic(nil)", w.Code, http.StatusInternalServerError)
	}
}
