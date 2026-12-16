package payment

import (
	"errors"
	"log"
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

// InitializeTransaction handles POST /payment/initialize.
//
//	@Summary		Start a payment
//	@Description	Starts a Paystack transaction for one of your orders. Send the customer to authorization_url. Reusing the idempotency_key returns the same transaction.
//	@Tags			Payments
//	@Accept			json
//	@Produce		json
//	@Param			body	body		InitializeTransactionRequest	true	"Order and idempotency key"
//	@Success		200		{object}	response.SuccessResponse{data=payment.InitializeTransactionResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		404	{object}	response.ErrorResponse	"Order not found"
//	@Failure		409	{object}	response.ErrorResponse	"Order already paid, expired, or a payment is in progress"
//	@Failure		429	{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		502	{object}	response.ErrorResponse	"Paystack could not process the request"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/payment/initialize [post]
func (h *Handler) InitializeTransaction(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var payload InitializeTransactionRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	result, err := h.service.InitializeTransaction(c.Request.Context(), payload, pid)
	if err != nil {
		log.Printf("InitializeTransaction failed for user %s, order %s: %v", pid, payload.OrderPublicID, err)
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[InitializeTransactionResponse]{
		Status:  "success",
		Message: "Transaction initialized",
		Data:    result,
	})
}

// VerifyTransactionStatus is what the frontend calls after Paystack redirects
// the customer's browser back to callback_url — the redirect itself proves
// nothing (no signature, browser-controlled), so this triggers the same
// verify-and-finalize path the webhook uses, then reports the outcome.
//
//	@Summary		Verify a payment
//	@Description	Call after Paystack redirects back to the shop. Checks the transaction with Paystack, finalizes the order if paid, and returns the payment status.
//	@Tags			Payments
//	@Produce		json
//	@Param			reference	path		string	true	"Paystack transaction reference"
//	@Success		200			{object}	response.SuccessResponse{data=payment.VerifyTransactionStatusResponse}
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		404	{object}	response.ErrorResponse	"Payment not found"
//	@Failure		429	{object}	response.ErrorResponse	"Rate limit exceeded"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/payment/verify/{reference} [get]
func (h *Handler) VerifyTransactionStatus(c *gin.Context) {
	pid := strings.TrimSpace(c.GetString(middleware.PublicIDContextKey))
	if pid == "" {
		mapped := response.MapError(appErr.ErrUnauthorized)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	reference := strings.TrimSpace(c.Param("reference"))
	if reference == "" {
		mapped := response.MapError(appErr.ErrInvalidRequestQuery)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	status, err := h.service.VerifyTransactionForUser(c.Request.Context(), pid, reference)
	if err != nil {
		log.Printf("VerifyTransactionStatus failed for reference %s: %v", reference, err)
		if !errors.Is(err, appErr.ErrPaymentNotFound) {
			err = appErr.ErrVerifyingTransaction
		}
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[VerifyTransactionStatusResponse]{
		Status:  "success",
		Message: "Transaction status verified",
		Data:    &VerifyTransactionStatusResponse{PaymentStatus: status},
	})
}
