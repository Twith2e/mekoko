package order

import "github.com/gin-gonic/gin"

// limiter guards order creation: each order holds stock until it expires, so
// creating orders in bulk would take products off sale.
func RegisterRoutes(rg *gin.RouterGroup, authGuard, limiter gin.HandlerFunc, handler *Handler) {
	order := rg.Group("/order", authGuard)

	{
		order.POST("/create", limiter, handler.CreateOrder)
		order.GET("", handler.ListOrders)
		order.GET("/:public_id", handler.GetOrder)
	}
}

// RegisterAdminRoutes wires the admin order endpoints. adminGuard reads the
// role authGuard sets, so authGuard must come first.
func RegisterAdminRoutes(rg *gin.RouterGroup, authGuard, adminGuard gin.HandlerFunc, handler *AdminHandler) {
	admin := rg.Group("/admin/orders", authGuard, adminGuard)

	{
		admin.GET("", handler.ListOrders)
		admin.GET("/:public_id", handler.GetOrder)
		admin.PATCH("/:public_id/status", handler.UpdateDeliveryStatus)
	}
}
