package cart

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/middleware"
	"mekoko/internal/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

// AddToCart handles POST /cart/add.
//
//	@Summary		Add to cart
//	@Description	The price is looked up on the server.
//	@Tags			Cart
//	@Accept			json
//	@Produce		json
//	@Param			body	body		AddToCartRequest	true	"Variant and quantity"
//	@Success		200		{object}	response.MessageResponse
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		404	{object}	response.ErrorResponse	"Variant not found"
//	@Failure		409	{object}	response.ErrorResponse	"Item unavailable"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/cart/add [post]
func (h *Handler) AddToCart(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var payload AddToCartRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.AddToCart(c.Request.Context(), pid, payload); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Product added to cart successfully",
	})
}

// FetchAllCartItems handles GET /cart.
//
//	@Summary	List cart items
//	@Tags		Cart
//	@Produce	json
//	@Success	200	{object}	response.SuccessResponse{data=[]cart.CartForUI}
//	@Security	BearerAuth
//	@Failure	401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure	500	{object}	response.ErrorResponse
//	@Router		/cart [get]
func (h *Handler) FetchAllCartItems(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	cartItems, err := h.service.FetchAllCartItems(c.Request.Context(), pid)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[[]CartForUI]{
		Status:  "success",
		Message: "Cart items successfully fetched",
		Data:    &cartItems,
	})
}

// RemoveFromCart handles DELETE /cart/{id}.
//
//	@Summary	Remove a cart item
//	@Tags		Cart
//	@Produce	json
//	@Param		id	path		string	true	"Cart item id"
//	@Success	200	{object}	response.MessageResponse
//	@Failure	400	{object}	response.ErrorResponse	"Missing id"
//	@Security	BearerAuth
//	@Failure	401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure	500	{object}	response.ErrorResponse
//	@Router		/cart/{id} [delete]
func (h *Handler) RemoveFromCart(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	cartItemID := strings.TrimSpace(c.Param("id"))
	if cartItemID == "" {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if err := h.service.RemoveFromCart(c.Request.Context(), pid, cartItemID); err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Cart item successfully removed",
	})
}
