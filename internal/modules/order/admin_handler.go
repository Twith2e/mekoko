package order

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// wat is Nigerian time. Nigeria has no daylight saving, so a fixed offset is
// exact and needs no time zone database on the server.
var wat = time.FixedZone("WAT", 60*60)

type AdminHandler struct {
	service *Service
}

func NewAdminHandler(service *Service) *AdminHandler {
	return &AdminHandler{service: service}
}

func respondError(c *gin.Context, err error) {
	mapped := response.MapError(err)
	c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
		Status: "error",
		Error:  &mapped.Error,
	})
}

// ListOrders handles GET /admin/orders.
//
//	@Summary		List all orders
//	@Description	Amounts are in kobo. from and to are YYYY-MM-DD in Nigerian time (WAT), both inclusive. payment_status: pending, failed, success. delivery_status: stitching, yarn_ready, in_transit, delivered, cancelled, tangled. search matches an exact order id, or part of the customer email, recipient name or phone. Defaults: page 1, limit 20.
//	@Tags			Admin Orders
//	@Produce		json
//	@Param			query	query		AdminListOrdersQuery	false	"Filters and pagination"
//	@Success		200		{object}	response.SuccessResponse{data=[]order.AdminOrderSummaryResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid query or from after to"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/orders [get]
func (h *AdminHandler) ListOrders(c *gin.Context) {
	var query AdminListOrdersQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		respondError(c, appErr.ErrInvalidRequestQuery)
		return
	}
	if query.Page == 0 {
		query.Page = 1
	}
	if query.Limit == 0 {
		query.Limit = 20
	}

	filter := AdminOrderFilter{
		PaymentStatus:  query.PaymentStatus,
		DeliveryStatus: query.DeliveryStatus,
		Search:         strings.TrimSpace(query.Search),
	}
	// The binding already checked the format, so these parses can't fail.
	if query.From != "" {
		from, _ := time.ParseInLocation(time.DateOnly, query.From, wat)
		filter.From = &from
	}
	if query.To != "" {
		to, _ := time.ParseInLocation(time.DateOnly, query.To, wat)
		// Include the whole of the "to" day.
		end := to.AddDate(0, 0, 1)
		filter.To = &end
	}
	if filter.From != nil && filter.To != nil && !filter.From.Before(*filter.To) {
		respondError(c, appErr.ErrInvalidRequestQuery)
		return
	}

	orders, count, err := h.service.ListOrdersForAdmin(c.Request.Context(), filter, query.Limit, (query.Page-1)*query.Limit)
	if err != nil {
		respondError(c, err)
		return
	}

	dto := make([]AdminOrderSummaryResponse, 0, len(orders))
	for _, o := range orders {
		dto = append(dto, toAdminOrderSummary(o))
	}

	c.JSON(http.StatusOK, response.APIResponse[[]AdminOrderSummaryResponse]{
		Status: "success",
		Data:   &dto,
		Page:   query.Page,
		Limit:  query.Limit,
		Total:  count,
	})
}

// GetOrder handles GET /admin/orders/{public_id}.
//
//	@Summary		Get an order
//	@Description	Full detail with items, payments and refunds. Amounts are in kobo.
//	@Tags			Admin Orders
//	@Produce		json
//	@Param			public_id	path		string	true	"Order id"
//	@Success		200			{object}	response.SuccessResponse{data=order.AdminOrderDetailResponse}
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Order not found"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/orders/{public_id} [get]
func (h *AdminHandler) GetOrder(c *gin.Context) {
	detail, err := h.service.GetOrderDetailForAdmin(c.Request.Context(), c.Param("public_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	respondOrderDetail(c, detail, "")
}

// UpdateDeliveryStatus handles PATCH /admin/orders/{public_id}/status.
//
//	@Summary		Update delivery status
//	@Description	To cancel an order, use the cancel endpoint, which also refunds it.
//	@Tags			Admin Orders
//	@Accept			json
//	@Produce		json
//	@Param			public_id	path		string						true	"Order id"
//	@Param			body		body		UpdateDeliveryStatusRequest	true	"New status"
//	@Success		200			{object}	response.SuccessResponse{data=order.AdminOrderDetailResponse}
//	@Failure		400			{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Order not found"
//	@Failure		409	{object}	response.ErrorResponse	"Order not paid, already cancelled, or status change not allowed"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/orders/{public_id}/status [patch]
func (h *AdminHandler) UpdateDeliveryStatus(c *gin.Context) {
	var payload UpdateDeliveryStatusRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return
	}

	detail, err := h.service.UpdateDeliveryStatus(c.Request.Context(), c.Param("public_id"), DeliveryStatus(payload.DeliveryStatus))
	if err != nil {
		respondError(c, err)
		return
	}
	respondOrderDetail(c, detail, "Delivery status updated")
}

func toAdminOrderSummary(a AdminOrder) AdminOrderSummaryResponse {
	o := a.Order
	return AdminOrderSummaryResponse{
		OrderID:        o.PublicID,
		OrderedAt:      o.OrderedAt,
		PaymentStatus:  o.PaymentStatus,
		DeliveryStatus: string(o.DeliveryStatus),
		TotalAmount:    o.TotalAmount,
		Currency:       o.Currency,
		ItemCount:      a.ItemCount,
		CustomerName:   a.CustomerName,
		CustomerEmail:  a.CustomerEmail,
		RecipientName:  o.RecipientName,
		Phone:          o.Phone,
		City:           o.City,
		State:          o.State,
	}
}

func respondOrderDetail(c *gin.Context, d *AdminOrderDetail, message string) {
	o := d.Order
	dto := AdminOrderDetailResponse{
		AdminOrderSummaryResponse: toAdminOrderSummary(d.AdminOrder),
		Subtotal:                  o.Subtotal,
		DeliveryFee:               o.DeliveryFee,
		DiscountAmount:            o.DiscountAmount,
		FirstAddress:              o.FirstAddress,
		SecondAddress:             o.SecondAddress,
		PostalCode:                o.PostalCode,
		Country:                   o.Country,
		DeliveredAt:               o.DeliveredAt,
		CancelledAt:               d.CancelledAt,
		CancelReason:              d.CancelReason,
		Items:                     make([]AdminOrderItemResponse, 0, len(d.Items)),
		Payments:                  make([]AdminOrderPaymentResponse, 0, len(d.Payments)),
		Refunds:                   make([]AdminOrderRefundResponse, 0, len(d.Refunds)),
	}

	for _, f := range d.Refunds {
		dto.Refunds = append(dto.Refunds, AdminOrderRefundResponse{
			RefundID:         f.RefundID,
			PaymentReference: f.PaymentReference,
			Amount:           f.Amount,
			Currency:         f.Currency,
			Status:           f.Status,
			Reason:           f.Reason,
			LastError:        f.LastError,
			ProcessedAt:      f.ProcessedAt,
			CreatedAt:        f.CreatedAt,
		})
	}

	for _, i := range d.Items {
		dto.Items = append(dto.Items, AdminOrderItemResponse{
			ItemID:      i.ItemID,
			ProductID:   i.ProductPublicID,
			VariantID:   i.VariantPublicID,
			ProductName: i.ProductName,
			Color:       i.Color,
			Size:        i.Size,
			ImageURL:    i.ImageURL,
			Quantity:    i.Quantity,
			UnitPrice:   i.UnitPrice,
			TotalPrice:  i.TotalPrice,
		})
	}

	for _, p := range d.Payments {
		dto.Payments = append(dto.Payments, AdminOrderPaymentResponse{
			Reference: p.Reference,
			Status:    p.Status,
			Amount:    p.Amount,
			Currency:  p.Currency,
			PaidAt:    p.PaidAt,
			CreatedAt: p.CreatedAt,
		})
	}

	c.JSON(http.StatusOK, response.APIResponse[AdminOrderDetailResponse]{
		Status:  "success",
		Message: message,
		Data:    &dto,
	})
}
