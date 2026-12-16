package report

// Amounts are in kobo, like the order endpoints.

type Totals struct {
	PaidOrders     int64 `json:"paid_orders"`
	Revenue        int64 `json:"revenue"`
	ProductRevenue int64 `json:"product_revenue"`
	DeliveryFees   int64 `json:"delivery_fees"`
	Discounts      int64 `json:"discounts"`
	UnitsSold      int64 `json:"units_sold"`
	// AverageOrderValue is Revenue / PaidOrders, rounded down; 0 with no
	// orders.
	AverageOrderValue int64 `json:"average_order_value"`
}

type DayTotal struct {
	Date    string `json:"date"`
	Orders  int64  `json:"orders"`
	Revenue int64  `json:"revenue"`
}

type ProductSales struct {
	ProductID string `json:"product_id"`
	Name      string `json:"name"`
	UnitsSold int64  `json:"units_sold"`
	Revenue   int64  `json:"revenue"`
}

type LowStockVariant struct {
	ProductID     string `json:"product_id"`
	ProductName   string `json:"product_name"`
	VariantID     string `json:"variant_id"`
	Color         string `json:"color"`
	Size          string `json:"size"`
	StockQuantity int64  `json:"stock_quantity"`
}

type SalesReport struct {
	// From and To are the dates covered, both inclusive, YYYY-MM-DD.
	From        string            `json:"from"`
	To          string            `json:"to"`
	Totals      Totals            `json:"totals"`
	Daily       []DayTotal        `json:"daily"`
	TopProducts []ProductSales    `json:"top_products"`
	LowStock    []LowStockVariant `json:"low_stock"`
	// Fulfilment counts paid orders by delivery status across all time,
	// not just this period: it is the current workload.
	Fulfilment map[string]int64 `json:"fulfilment"`
}

type SalesReportQuery struct {
	From string `form:"from" binding:"omitempty,datetime=2006-01-02"`
	To   string `form:"to" binding:"omitempty,datetime=2006-01-02"`
	// LowStockThreshold lists variants with this many units or fewer.
	LowStockThreshold *int64 `form:"low_stock_threshold" binding:"omitempty,min=0,max=1000"`
	TopProducts       int    `form:"top_products" binding:"omitempty,min=1,max=50"`
}
