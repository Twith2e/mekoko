package user

import "github.com/gin-gonic/gin"

func RegisterRoutes(rg *gin.RouterGroup, authGuard gin.HandlerFunc, handler *Handler) {
	user := rg.Group("/profile", authGuard)

	user.GET("/me", handler.GetProfile)
}
