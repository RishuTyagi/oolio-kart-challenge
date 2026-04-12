package http

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/oolio/food-order/internal/domain"
)

type errorBody struct {
	Code    int    `json:"code"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, errType, message string) {
	writeJSON(w, status, errorBody{Code: status, Type: errType, Message: message})
}

// handleUsecaseError maps domain-layer errors to HTTP status codes.
func handleUsecaseError(w http.ResponseWriter, err error) {
	var notFound domain.ErrNotFound
	var invalidInput domain.ErrInvalidInput
	var validation domain.ErrValidation

	switch {
	case errors.As(err, &notFound):
		writeError(w, http.StatusNotFound, "not_found", err.Error())
	case errors.As(err, &invalidInput):
		// 400: structurally malformed — should rarely reach here from usecases
		writeError(w, http.StatusBadRequest, "invalid_input", err.Error())
	case errors.As(err, &validation):
		// 422: well-formed request that fails business-rule validation
		writeError(w, http.StatusUnprocessableEntity, "validation_error", err.Error())
	default:
		writeError(w, http.StatusInternalServerError, "internal_error", "an unexpected error occurred")
	}
}
