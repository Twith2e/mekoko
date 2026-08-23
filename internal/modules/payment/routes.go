package payment

import "github.com/gin-gonic/gin"

func RegisterRoutes(rg *gin.RouterGroup, authGuard gin.HandlerFunc, handler *Handler) {
	payment := rg.Group("/payment")

	{
		// Requires auth: only the authenticated owner can start a charge.
		payment.POST("/initialize", authGuard, handler.InitializeTransaction)
		// Not behind authGuard: Paystack calls this, not a logged-in user —
		// it's authenticated by the x-paystack-signature check instead.
		payment.POST("/webhook", handler.HandlePaystackEvent)
		payment.GET("/verify/:reference", authGuard, handler.VerifyTransactionStatus)
	}
}
