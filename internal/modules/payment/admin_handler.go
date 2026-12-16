package payment

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
)

type AdminHandler struct {
	service *Service
}

func NewAdminHandler(service *Service) *AdminHandler {
	return &AdminHandler{service: service}
}

func respondAdminError(c *gin.Context, err error) {
	mapped := response.MapError(err)
	c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
		Status: "error",
		Error:  &mapped.Error,
	})
}

// CancelOrder cancels an order that hasn't shipped, puts its stock back and
// refunds its payments through Paystack. The response lists the refunds;
// one that couldn't be sent has status "failed" and a last_error.
func (h *AdminHandler) CancelOrder(c *gin.Context) {
	var payload CancelOrderRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondAdminError(c, appErr.ErrInvalidRequestBody)
		return
	}

	orderID := c.Param("public_id")
	refunds, err := h.service.CancelOrder(c.Request.Context(), orderID, strings.TrimSpace(payload.Reason))
	if err != nil {
		respondAdminError(c, err)
		return
	}

	respondRefunds(c, orderID, refunds, "Order cancelled")
}

// RetryRefunds resends the order's failed refunds.
func (h *AdminHandler) RetryRefunds(c *gin.Context) {
	orderID := c.Param("public_id")
	refunds, err := h.service.RetryRefunds(c.Request.Context(), orderID)
	if err != nil {
		respondAdminError(c, err)
		return
	}

	respondRefunds(c, orderID, refunds, "Refund retried")
}

func respondRefunds(c *gin.Context, orderID string, refunds []Refund, message string) {
	dto := CancelOrderResponse{OrderID: orderID, Refunds: make([]RefundResponse, 0, len(refunds))}
	for _, f := range refunds {
		dto.Refunds = append(dto.Refunds, RefundResponse{
			RefundID:         f.PublicID,
			PaymentReference: f.PaymentReference,
			Amount:           f.Amount,
			Currency:         f.Currency,
			Status:           f.Status,
			LastError:        f.LastError,
		})
	}

	c.JSON(http.StatusOK, response.APIResponse[CancelOrderResponse]{
		Status:  "success",
		Message: message,
		Data:    &dto,
	})
}
