package cart

type AddToCartRequest struct {
	// The price is looked up server-side; a client-supplied price is never
	// trusted. Any unit_price_at_selection the client still sends is ignored.
	VariantID string `json:"variant_id" binding:"required"`
	Quantity  int64  `json:"quantity" binding:"required,gt=0,lte=20"`
}
