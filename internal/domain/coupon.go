package domain

// DiscountPct is a percentage (e.g. 10.0 = 10%) to deduct from the subtotal.
type Coupon struct {
	Code        string
	DiscountPct float64
}

type CouponValidator interface {
	Validate(code string) (*Coupon, error)
}
