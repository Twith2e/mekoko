package order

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

func (h *Handler) CreateOrder(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var payload CreateOrderRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	order, err := h.service.CreateOrder(c.Request.Context(), pid, payload)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	dto := CreateOrderResponse{
		OrderID: order.PublicID,
	}

	c.JSON(http.StatusOK, response.APIResponse[CreateOrderResponse]{
		Status:  "success",
		Message: "Order created",
		Data:    &dto,
	})
}

func (h *Handler) ListOrders(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var query ListOrdersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestQuery)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if query.Page == 0 {
		query.Page = 1
	}
	if query.Limit == 0 {
		query.Limit = 10
	}

	orders, count, err := h.service.ListOrdersForUser(c.Request.Context(), pid, query.Limit, (query.Page-1)*query.Limit)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	dto := make([]OrderResponse, 0, len(orders))
	for _, order := range orders {
		dto = append(dto, OrderResponse{
			OrderID:        order.PublicID,
			Subtotal:       order.Subtotal,
			TotalAmount:    order.TotalAmount,
			DeliveryFee:    order.DeliveryFee,
			DeliveryStatus: string(order.DeliveryStatus),
			PaymentStatus:  order.PaymentStatus,
			Currency:       order.Currency,
			RecipientName:  order.RecipientName,
			Phone:          order.Phone,
			FirstAddress:   order.FirstAddress,
			SecondAddress:  order.SecondAddress,
			City:           order.City,
			State:          order.State,
			PostalCode:     order.PostalCode,
			Country:        order.Country,
		})
	}

	c.JSON(http.StatusOK, response.APIResponse[[]OrderResponse]{
		Status: "success",
		Data:   &dto,
		Page:   query.Page,
		Limit:  query.Limit,
		Total:  count,
	})
}

func (h *Handler) GetOrder(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	orderPublicID := strings.TrimSpace(c.Param("public_id"))
	if orderPublicID == "" {
		mapped := response.MapError(appErr.ErrInvalidRequestQuery)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	order, err := h.service.GetOrderByPublicIDForUser(c.Request.Context(), pid, orderPublicID)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	dto := OrderResponse{
		OrderID:        order.PublicID,
		Subtotal:       order.Subtotal,
		TotalAmount:    order.TotalAmount,
		DeliveryFee:    order.DeliveryFee,
		DeliveryStatus: string(order.DeliveryStatus),
		PaymentStatus:  order.PaymentStatus,
		Currency:       order.Currency,
		RecipientName:  order.RecipientName,
		Phone:          order.Phone,
		FirstAddress:   order.FirstAddress,
		SecondAddress:  order.SecondAddress,
		City:           order.City,
		State:          order.State,
		PostalCode:     order.PostalCode,
		Country:        order.Country,
	}

	c.JSON(http.StatusOK, response.APIResponse[OrderResponse]{
		Status: "success",
		Data:   &dto,
	})
}
