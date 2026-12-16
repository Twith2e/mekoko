package waitlist

import "github.com/gin-gonic/gin"

// The list of waitlisted emails is personal data: only admins may read it.
// Joining and the public count stay open.
func AddRoute(rg *gin.RouterGroup, authGuard, adminGuard gin.HandlerFunc, handler *Handler) {
	waitlist := rg.Group("/waitlist")

	{
		waitlist.POST("/join", handler.JoinWaitlist)
		waitlist.GET("/count", handler.GetWaitlistCount)
		waitlist.GET("/entries", authGuard, adminGuard, handler.FetchWaitlistedEmails)
	}
}
