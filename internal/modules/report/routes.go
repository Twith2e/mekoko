package report

import "github.com/gin-gonic/gin"

// RegisterRoutes wires the admin reports. adminGuard reads the role
// authGuard sets, so authGuard must come first.
func RegisterRoutes(rg *gin.RouterGroup, authGuard, adminGuard gin.HandlerFunc, handler *Handler) {
	reports := rg.Group("/admin/reports", authGuard, adminGuard)

	{
		reports.GET("/sales", handler.SalesReport)
	}
}
