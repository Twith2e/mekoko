package auth

import "github.com/gin-gonic/gin"

// RegisterRoutes wires the auth endpoints. limiter guards every endpoint that
// takes credentials or tokens from an anonymous caller, against password
// guessing and email flooding.
func RegisterRoutes(r *gin.RouterGroup, authGuard, adminGuard, limiter gin.HandlerFunc, handler *Handler, adminHandler *AdminHandler) {
	auth := r.Group("/auth")

	{
		auth.POST("/register", limiter, handler.Register)
		auth.POST("/login", limiter, handler.Login)
		auth.POST("/refresh", limiter, handler.RefreshAccessToken)
		auth.POST("/password/forgot", limiter, handler.ForgotPassword)
		auth.PATCH("/password/reset", limiter, handler.ResetPassword)
	}

	{
		auth.POST("/logout", authGuard, handler.Logout)
		auth.PATCH("/password/change", authGuard, limiter, handler.ChangePassword)
	}

	// adminGuard reads the role authGuard sets, so it must always come after
	// authGuard. Login, refresh and logout are the same as for users: the
	// role comes from the database, not from the route.
	adminAuth := r.Group("/admin/auth")
	{
		adminAuth.POST("/register", authGuard, adminGuard, adminHandler.Register)
		adminAuth.POST("/login", limiter, handler.Login)
		adminAuth.POST("/refresh", limiter, handler.RefreshAccessToken)
		adminAuth.POST("/logout", authGuard, handler.Logout)
	}
}
