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

func (h *AdminHandler) GetOrder(c *gin.Context) {
	detail, err := h.service.GetOrderDetailForAdmin(c.Request.Context(), c.Param("public_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	respondOrderDetail(c, detail, "")
}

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
