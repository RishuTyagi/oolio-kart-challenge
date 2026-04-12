package domain

// ErrInvalidInput signals a 400 Bad Request — malformed or unparseable request.
type ErrInvalidInput string

func (e ErrInvalidInput) Error() string { return string(e) }

// ErrValidation signals a 422 Unprocessable Entity — the request is well-formed
// but fails business-rule validation (empty items, zero quantity, invalid coupon…).
type ErrValidation string

func (e ErrValidation) Error() string { return string(e) }

// ErrNotFound signals a 404-level client error.
type ErrNotFound string

func (e ErrNotFound) Error() string { return string(e) }

// ErrInvalidCoupon is returned by the order usecase when the provided code
// does not satisfy the validation rules (422 Unprocessable Entity).
const ErrInvalidCoupon = ErrValidation("invalid coupon code")
