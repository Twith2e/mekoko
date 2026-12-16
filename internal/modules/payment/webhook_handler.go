package payment

import (
	"encoding/json"
	"log"
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

// HandlePaystackEvent receives Paystack's webhook. The raw body is read
// exactly once: it's needed both for the HMAC signature check and for
// parsing the event, and Gin's body reader can't be read twice (c.BindJSON
// would drain it on the first call, leaving nothing for a second). Signature
// validation is inline rather than middleware — see project notes — so both
// concerns live in this one function using the same byte slice.
//
//	@Summary		Paystack webhook
//	@Description	Called by Paystack, not by clients. Authenticated by the x-paystack-signature header. Handles charge.success and refund.* events; other events get 200 and are ignored.
//	@Tags			Payments
//	@Accept			json
//	@Produce		json
//	@Param			x-paystack-signature	header		string				true	"HMAC-SHA512 of the body with the Paystack secret key"
//	@Param			body					body		PaystackEnvelope	true	"Paystack event"
//	@Success		200						{object}	response.MessageResponse
//	@Failure		400						{object}	response.ErrorResponse	"Invalid body"
//	@Failure		401						{object}	response.ErrorResponse	"Invalid signature"
//	@Router			/payment/webhook [post]
func (h *Handler) HandlePaystackEvent(c *gin.Context) {
	rawData, err := c.GetRawData()
	if err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		log.Printf("webhook: invalid body (%d bytes): %v", len(rawData), err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	signature := c.GetHeader("x-paystack-signature")
	if !h.service.ValidateWebhookSignature(signature, rawData) {
		mapped := response.MapError(appErr.ErrUnauthorized)
		log.Printf("webhook signature validation failed")
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	var envelope PaystackEnvelope
	if err := json.Unmarshal(rawData, &envelope); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestBody)
		log.Printf("webhook: invalid body (%d bytes): %v", len(rawData), err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	ctx := c.Request.Context()

	switch envelope.Event {
	case "charge.success":
		var transactionEvent PaystackTransactionEvent
		if err := json.Unmarshal(rawData, &transactionEvent); err != nil {
			mapped := response.MapError(appErr.ErrInvalidRequestBody)
			log.Printf("webhook: invalid charge.success body (%d bytes): %v", len(rawData), err)
			c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
				Status: "error",
				Error:  &mapped.Error,
			})
			return
		}

		if _, err := h.service.VerifyAndFinalizeTransaction(ctx, transactionEvent.Data.Reference); err != nil {
			log.Printf("failed to finalize transaction: %v, reference=%s", err, transactionEvent.Data.Reference)
		}

	case "refund.pending", "refund.processing", "refund.processed", "refund.failed", "refund.needs-attention":
		// Only the transaction reference is read from the payload; the
		// refund's status is fetched from Paystack. If the reference is
		// missing, the refund job picks the change up instead.
		var refundEvent PaystackRefundEvent
		if err := json.Unmarshal(rawData, &refundEvent); err != nil || refundEvent.Data.TransactionReference == "" {
			log.Printf("webhook: %s without a transaction reference (%d bytes)", envelope.Event, len(rawData))
			break
		}
		h.service.HandleRefundEvent(ctx, refundEvent.Data.TransactionReference)

		// Unhandled event types fall through and still get a 200 below —
		// Paystack retries (and can eventually flag the URL unhealthy) on
		// non-2xx, and an event we don't act on isn't a failure.
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Event processed successfully",
	})
}
