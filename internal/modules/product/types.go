package product

type FilterType string

const (
	FilterPriceASC    FilterType = "price_asc"
	FilterPriceDESC   FilterType = "price_desc"
	FilterOldestFirst FilterType = "oldest_first"
	FilterNewestFirst FilterType = "newest_first"
	FilterDefault     FilterType = "id"
)

type NewProduct struct {
	PublicID           string
	Name               string
	Description        string
	DiscountPercentage int
	BasePrice          int64
	Slug               string
}

type NewVariant struct {
	PublicID      string
	ProductID     int64
	Color         string
	StockQuantity int64
	Size          string
	ImageURL      string
}

// ProductUpdate holds the product fields to change; nil means leave as is.
// BasePrice is in kobo.
type ProductUpdate struct {
	Name               *string
	Description        *string
	BasePrice          *int64
	DiscountPercentage *int
	IsActive           *bool
}

// VariantUpdate holds the variant fields to change; nil means leave as is.
// StockDelta is added to the current stock (negative to remove units).
type VariantUpdate struct {
	Color      *string
	Size       *string
	ImageURL   *string
	IsActive   *bool
	StockDelta *int64
}

type Filter struct {
	Order    FilterType
	Color    []string
	MinPrice *int64
	MaxPrice *int64
}
