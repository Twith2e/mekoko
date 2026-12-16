package payment

import "github.com/gin-gonic/gin"

// limiter guards the endpoints that call Paystack on the user's behalf.
func RegisterRoutes(rg *gin.RouterGroup, authGuard, limiter gin.HandlerFunc, handler *Handler) {
	payment := rg.Group("/payment")

	{
		// Requires auth: only the authenticated owner can start a charge.
		payment.POST("/initialize", authGuard, limiter, handler.InitializeTransaction)
		// Not behind authGuard: Paystack calls this, not a logged-in user —
		// it's authenticated by the x-paystack-signature check instead.
		payment.POST("/webhook", handler.HandlePaystackEvent)
		payment.GET("/verify/:reference", authGuard, limiter, handler.VerifyTransactionStatus)
	}
}

// RegisterAdminRoutes wires the admin endpoints that move money. They sit
// under /admin/orders beside the order module's admin routes. adminGuard
// reads the role authGuard sets, so authGuard must come first.
func RegisterAdminRoutes(rg *gin.RouterGroup, authGuard, adminGuard gin.HandlerFunc, handler *AdminHandler) {
	admin := rg.Group("/admin/orders", authGuard, adminGuard)

	{
		admin.POST("/:public_id/cancel", handler.CancelOrder)
		admin.POST("/:public_id/refund/retry", handler.RetryRefunds)
	}
}
