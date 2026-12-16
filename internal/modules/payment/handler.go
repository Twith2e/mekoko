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
