package user

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/middleware"
	"mekoko/internal/response"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{service: svc}
}

func (h *Handler) GetProfile(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	user, err := h.service.GetProfile(c.Request.Context(), pid)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	dto := &ProfileResponse{
		ID:         user.UUID,
		Name:       user.FirstName + " " + user.LastName,
		Email:      user.Email,
		DateJoined: user.CreatedAt.Format("2006-01-02"),
	}

	c.JSON(200, response.APIResponse[*ProfileResponse]{
		Status:  "success",
		Message: "Profile fetched successfully",
		Data:    &dto,
	})
}
