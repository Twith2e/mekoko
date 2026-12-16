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
//
//	@Summary		Cancel and refund an order
//	@Description	For orders that have not shipped. Puts the stock back and refunds the payments through Paystack. A refund that could not be sent has status "failed" and a last_error; retry it with the retry endpoint. Amounts are in kobo.
//	@Tags			Admin Orders
//	@Accept			json
//	@Produce		json
//	@Param			public_id	path		string				true	"Order id"
//	@Param			body		body		CancelOrderRequest	true	"Cancellation reason"
//	@Success		200			{object}	response.SuccessResponse{data=payment.CancelOrderResponse}
//	@Failure		400			{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Order not found"
//	@Failure		409	{object}	response.ErrorResponse	"Order already cancelled or shipped"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/orders/{public_id}/cancel [post]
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
//
//	@Summary		Retry failed refunds
//	@Description	Resends the order's failed refunds. Amounts are in kobo.
//	@Tags			Admin Orders
//	@Produce		json
//	@Param			public_id	path		string	true	"Order id"
//	@Success		200			{object}	response.SuccessResponse{data=payment.CancelOrderResponse}
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Order or refund not found"
//	@Failure		409	{object}	response.ErrorResponse	"No refund can be retried"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/orders/{public_id}/refund/retry [post]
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
