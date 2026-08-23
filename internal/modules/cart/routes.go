package cart

import "github.com/gin-gonic/gin"

func RegisterRoutes(rg *gin.RouterGroup, authGuard gin.HandlerFunc, handler *Handler) {
	cart := rg.Group("/cart", authGuard)
	{
		cart.POST("/add", handler.AddToCart)
		cart.GET("", handler.FetchAllCartItems)
		cart.DELETE("/:id", handler.RemoveFromCart)
	}
}
