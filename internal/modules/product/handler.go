package product

import (
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"net/http"

	"github.com/gin-gonic/gin"
)

type Handler struct {
	Service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{Service: service}
}

// GetProducts handles GET /product.
//
//	@Summary		List products
//	@Description	Active products with their variants, paginated. Prices are in naira. order is one of price_asc, price_desc, oldest_first, newest_first. Repeat color to match several colours. Defaults: page 1, limit 10.
//	@Tags			Products
//	@Produce		json
//	@Param			query	query		GetProductsWithFilterQuery	false	"Filters and pagination"
//	@Success		200		{object}	response.SuccessResponse{data=[]product.GetProductsResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid query or min_price above max_price"
//	@Failure		500		{object}	response.ErrorResponse
//	@Router			/product [get]
func (h *Handler) GetProducts(c *gin.Context) {
	var query GetProductsWithFilterQuery
	if err := c.ShouldBindQuery(&query); err != nil {
		mapped := response.MapError(appErr.ErrInvalidRequestQuery)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	if query.MaxPrice != nil && query.MinPrice != nil && *query.MaxPrice < *query.MinPrice {
		mapped := response.MapError(appErr.ErrInvalidPriceRange)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	filter := Filter{
		Order:    FilterType(query.Order),
		Color:    query.Color,
		MinPrice: query.MinPrice,
		MaxPrice: query.MaxPrice,
	}

	products, count, err := h.Service.GetProductsWithFilter(c.Request.Context(), query.Limit, (query.Page-1)*query.Limit, filter)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	dto := make([]GetProductsResponse, 0, len(products))
	for _, p := range products {
		prod := GetProductsResponse{
			ID:                 p.PublicID,
			Name:               p.Name,
			Description:        p.Description,
			BasePrice:          p.BasePrice / 100,
			DiscountPercentage: p.DiscountPercentage,
			Slug:               p.Slug,
			Variants:           []VariantResponse{},
		}
		for _, v := range p.Variants {
			prod.Variants = append(prod.Variants, VariantResponse{
				ID:            v.PublicID,
				Color:         v.Color,
				Size:          v.Size,
				ImageURL:      v.ImageURL,
				StockQuantity: v.StockQuantity,
			})
		}
		dto = append(dto, prod)
	}

	if query.Page == 0 {
		query.Page = 1
	}

	if query.Limit == 0 {
		query.Limit = 10
	}

	c.JSON(http.StatusOK, response.APIResponse[[]GetProductsResponse]{
		Status:  "success",
		Message: "Products fetched successfully",
		Data:    &dto,
		Page:    query.Page,
		Limit:   query.Limit,
		Total:   count,
	})
}

// GetProductByPublicID handles GET /product/{public_id}.
//
//	@Summary	Get a product by id
//	@Tags		Products
//	@Produce	json
//	@Param		public_id	path		string	true	"Product id"
//	@Success	200			{object}	response.SuccessResponse{data=product.GetProductsResponse}
//	@Failure	404			{object}	response.ErrorResponse	"Product not found"
//	@Failure	500			{object}	response.ErrorResponse
//	@Router		/product/{public_id} [get]
func (h *Handler) GetProductByPublicID(c *gin.Context) {
	publicID := c.Param("public_id")
	product, err := h.Service.GetProductByPublicID(c.Request.Context(), publicID)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	variantDTO := make([]VariantResponse, 0, len(product.Variants))
	for _, v := range product.Variants {
		variantDTO = append(variantDTO, VariantResponse{
			ID:            v.PublicID,
			Color:         v.Color,
			Size:          v.Size,
			ImageURL:      v.ImageURL,
			StockQuantity: v.StockQuantity,
		})
	}

	dto := GetProductsResponse{
		ID:                 product.PublicID,
		Name:               product.Name,
		Description:        product.Description,
		BasePrice:          product.BasePrice / 100,
		DiscountPercentage: product.DiscountPercentage,
		Slug:               product.Slug,
		Variants:           variantDTO,
	}

	c.JSON(http.StatusOK, response.APIResponse[GetProductsResponse]{
		Status:  "success",
		Message: "Product fetched successfully",
		Data:    &dto,
	})
}

// GetProductBySlug handles GET /product/slug/{slug}.
//
//	@Summary	Get a product by slug
//	@Tags		Products
//	@Produce	json
//	@Param		slug	path		string	true	"Product slug"
//	@Success	200		{object}	response.SuccessResponse{data=product.GetProductsResponse}
//	@Failure	404		{object}	response.ErrorResponse	"Product not found"
//	@Failure	500		{object}	response.ErrorResponse
//	@Router		/product/slug/{slug} [get]
func (h *Handler) GetProductBySlug(c *gin.Context) {
	slug := c.Param("slug")
	product, err := h.Service.GetProductBySlug(c.Request.Context(), slug)
	if err != nil {
		mapped := response.MapError(err)
		c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
			Status: "error",
			Error:  &mapped.Error,
		})
		return
	}

	variantDTO := make([]VariantResponse, 0, len(product.Variants))
	for _, v := range product.Variants {
		variantDTO = append(variantDTO, VariantResponse{
			ID:            v.PublicID,
			Color:         v.Color,
			Size:          v.Size,
			ImageURL:      v.ImageURL,
			StockQuantity: v.StockQuantity,
		})
	}

	dto := GetProductsResponse{
		ID:                 product.PublicID,
		Name:               product.Name,
		Description:        product.Description,
		BasePrice:          product.BasePrice / 100,
		DiscountPercentage: product.DiscountPercentage,
		Slug:               product.Slug,
		Variants:           variantDTO,
	}

	c.JSON(http.StatusOK, response.APIResponse[GetProductsResponse]{
		Status:  "success",
		Message: "Product fetched successfully",
		Data:    &dto,
	})
}
