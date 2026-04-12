package domain

// Coupon represents a validated coupon and its associated discount.
// DiscountPct is the percentage (e.g. 10.0 = 10%) to deduct from the subtotal.
// Today every valid coupon carries the same flat rate; extend this struct
// (and the CouponValidator implementation) when per-coupon rates are needed.
type Coupon struct {
	Code        string
	DiscountPct float64
}

// CouponValidator validates a coupon code and returns its discount terms.
type CouponValidator interface {
	Validate(code string) (*Coupon, error)
}
