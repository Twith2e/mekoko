package product

// Prices in requests and responses are in naira; the database stores kobo.

// The discount limit of 90 matches the CHECK constraint on products.

type Variant struct {
	Color         string `json:"color" binding:"required,max=50"`
	ImageURL      string `json:"image_url" binding:"required,url"`
	Size          string `json:"size" binding:"max=50"`
	StockQuantity int64  `json:"stock_quantity" binding:"min=0,max=100000"`
}

type VariantResponse struct {
	ID            string `json:"id"`
	Color         string `json:"color"`
	Size          string `json:"size"`
	ImageURL      string `json:"image_url"`
	StockQuantity int64  `json:"stock_quantity"`
}

type AddProductsRequest struct {
	Name               string    `json:"name" binding:"required,max=200"`
	Description        string    `json:"description" binding:"required,max=5000"`
	BasePrice          int64     `json:"base_price" binding:"required,gt=0"`
	DiscountPercentage int       `json:"discount_percentage" binding:"min=0,max=90"`
	Variants           []Variant `json:"variants" binding:"required,min=1,max=20,dive"`
}

// UpdateProductRequest changes only the fields that are sent. Send
// "discount_percentage": 0 to remove a discount. The slug does not change
// when the name does, so links to the product keep working.
type UpdateProductRequest struct {
	Name               *string `json:"name" binding:"omitempty,min=1,max=200"`
	Description        *string `json:"description" binding:"omitempty,min=1,max=5000"`
	BasePrice          *int64  `json:"base_price" binding:"omitempty,gt=0"`
	DiscountPercentage *int    `json:"discount_percentage" binding:"omitempty,min=0,max=90"`
	IsActive           *bool   `json:"is_active"`
}

// UpdateVariantRequest changes only the fields that are sent.
// stock_delta is added to the current stock: 10 to restock ten units, -2 to
// write off two. It is a change rather than a new total so that it stays
// correct while customers are buying the same variant.
type UpdateVariantRequest struct {
	Color      *string `json:"color" binding:"omitempty,min=1,max=50"`
	Size       *string `json:"size" binding:"omitempty,max=50"`
	ImageURL   *string `json:"image_url" binding:"omitempty,url"`
	IsActive   *bool   `json:"is_active"`
	StockDelta *int64  `json:"stock_delta" binding:"omitempty,min=-100000,max=100000"`
}

type GetProductsResponse struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Description        string            `json:"description"`
	BasePrice          int64             `json:"base_price"`
	DiscountPercentage int               `json:"discount_percentage"`
	Slug               string            `json:"slug"`
	Variants           []VariantResponse `json:"variants"`
}

type AdminVariantResponse struct {
	ID            string `json:"id"`
	Color         string `json:"color"`
	Size          string `json:"size"`
	ImageURL      string `json:"image_url"`
	StockQuantity int64  `json:"stock_quantity"`
	IsActive      bool   `json:"is_active"`
}

type AdminProductResponse struct {
	ID                 string                 `json:"id"`
	Name               string                 `json:"name"`
	Description        string                 `json:"description"`
	BasePrice          int64                  `json:"base_price"`
	DiscountPercentage int                    `json:"discount_percentage"`
	Slug               string                 `json:"slug"`
	IsActive           bool                   `json:"is_active"`
	Variants           []AdminVariantResponse `json:"variants"`
}

type GetProductsWithFilterQuery struct {
	Order    string   `form:"order" binding:"omitempty,oneof=price_asc price_desc oldest_first newest_first"`
	Color    []string `form:"color" binding:"omitempty"`
	MinPrice *int64   `form:"min_price" binding:"omitempty,gt=0"`
	MaxPrice *int64   `form:"max_price" binding:"omitempty,gt=0"`
	Page     int      `form:"page" binding:"omitempty,min=1"`
	Limit    int      `form:"limit" binding:"omitempty,min=1,max=100"`
}

type GetProducts struct {
	Page  int `form:"page" binding:"omitempty,min=1"`
	Limit int `form:"limit" binding:"omitempty,min=1,max=100"`
}
