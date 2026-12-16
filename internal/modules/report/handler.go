package report

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// wat is Nigerian time, which has no daylight saving.
var wat = time.FixedZone("WAT", 60*60)

const (
	defaultPeriodDays        = 30
	maxPeriodDays            = 366
	defaultTopProducts       = 10
	defaultLowStockThreshold = 5
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func respondError(c *gin.Context, err error) {
	mapped := response.MapError(err)
	c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
		Status: "error",
		Error:  &mapped.Error,
	})
}

// SalesReport serves GET /admin/reports/sales?from=YYYY-MM-DD&to=YYYY-MM-DD.
// Both dates are inclusive, in Nigerian time. With no dates it covers the
// last 30 days, today included.
//
//	@Summary		Sales report
//	@Description	from and to are YYYY-MM-DD in Nigerian time, both inclusive, at most 366 days apart. Default: the last 30 days. Amounts are in kobo. fulfilment counts paid orders by delivery status across all time.
//	@Tags			Admin Reports
//	@Produce		json
//	@Param			query	query		SalesReportQuery	false	"Period and options"
//	@Success		200		{object}	response.SuccessResponse{data=report.SalesReport}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid query or period"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/reports/sales [get]
func (h *Handler) SalesReport(c *gin.Context) {
	var query SalesReportQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		respondError(c, appErr.ErrInvalidRequestQuery)
		return
	}

	now := time.Now().In(wat)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, wat)

	// The binding checked the formats, so these parses can't fail.
	toDay := today
	if query.To != "" {
		toDay, _ = time.ParseInLocation(time.DateOnly, query.To, wat)
	}
	fromDay := toDay.AddDate(0, 0, -(defaultPeriodDays - 1))
	if query.From != "" {
		fromDay, _ = time.ParseInLocation(time.DateOnly, query.From, wat)
	}

	end := toDay.AddDate(0, 0, 1)
	if !fromDay.Before(end) || end.Sub(fromDay) > maxPeriodDays*24*time.Hour {
		respondError(c, appErr.ErrInvalidRequestQuery)
		return
	}

	topN := query.TopProducts
	if topN == 0 {
		topN = defaultTopProducts
	}
	threshold := int64(defaultLowStockThreshold)
	if query.LowStockThreshold != nil {
		threshold = *query.LowStockThreshold
	}

	report, err := h.service.SalesReport(c.Request.Context(), fromDay, end,
		fromDay.Format(time.DateOnly), toDay.Format(time.DateOnly), topN, threshold)
	if err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[SalesReport]{
		Status: "success",
		Data:   report,
	})
}
