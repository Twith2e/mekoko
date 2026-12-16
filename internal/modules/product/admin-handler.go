package product

import (
	"context"
	"encoding/json"
	"log"
	"mekoko/internal/domain"
	appErr "mekoko/internal/errors"
	"mekoko/internal/response"
	"mime/multipart"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/gin-gonic/gin/binding"
)

type AdminHandler struct {
	Service      *Service
	FileUploader FileUploader
}

func NewAdminHandler(service *Service, fileUploader FileUploader) *AdminHandler {
	return &AdminHandler{Service: service, FileUploader: fileUploader}
}

func respondError(c *gin.Context, err error) {
	mapped := response.MapError(err)
	c.AbortWithStatusJSON(mapped.Status, response.APIResponse[any]{
		Status: "error",
		Error:  &mapped.Error,
	})
}

// AddProducts takes a multipart form: "data" holds the AddProductsRequest
// JSON, and "images" holds one image per variant, in the same order as
// data.variants. A variant with no matching image must give image_url.
//
//	@Summary		Add a product
//	@Description	Multipart form. "data" holds the AddProductsRequest as JSON. "images" holds one image per variant, in the same order as data.variants (send the field once per file); a variant with no matching image must give image_url. Body limit 20 MiB. Prices are in naira.
//	@Tags			Admin Products
//	@Accept			mpfd
//	@Produce		json
//	@Param			data	formData	string	true	"AddProductsRequest as JSON"
//	@Param			images	formData	file	false	"Variant images, in variant order"
//	@Success		200		{object}	response.MessageResponse
//	@Failure		400		{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		409	{object}	response.ErrorResponse	"Variant already exists"
//	@Failure		502	{object}	response.ErrorResponse	"Image upload failed"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products/add [post]
func (a *AdminHandler) AddProducts(c *gin.Context) {
	var payload AddProductsRequest
	if err := json.Unmarshal([]byte(c.PostForm("data")), &payload); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return
	}

	form, err := c.MultipartForm()
	if err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return
	}
	imageFiles := form.File["images"]

	for i := range payload.Variants {
		if i >= len(imageFiles) {
			break
		}
		url, err := a.upload(c.Request.Context(), imageFiles[i])
		if err != nil {
			respondError(c, err)
			return
		}
		payload.Variants[i].ImageURL = url
	}

	// json.Unmarshal skips the binding tags, so validate explicitly, after
	// the uploads have filled in the image URLs.
	if err := binding.Validator.ValidateStruct(&payload); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return
	}

	if err := a.Service.AddProducts(c.Request.Context(), payload); err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Product successfully added",
	})
}

func (a *AdminHandler) upload(ctx context.Context, header *multipart.FileHeader) (string, error) {
	file, err := header.Open()
	if err != nil {
		return "", appErr.ErrInvalidRequestBody
	}
	defer file.Close()

	url, err := a.FileUploader.UploadFile(ctx, file, header)
	if err != nil {
		log.Printf("failed to upload image %q: %v", header.Filename, err)
		return "", err
	}
	return url, nil
}

// bindJSONOrForm reads and validates the request body into dst. It takes
// plain JSON, or a multipart form whose "data" field holds the JSON and
// whose optional "image" field holds an image. An image is uploaded and its
// URL passed to setImage before dst is validated. On failure it has already
// written the error response and returns false.
func (a *AdminHandler) bindJSONOrForm(c *gin.Context, dst any, setImage func(url string)) bool {
	if !strings.HasPrefix(c.ContentType(), "multipart/") {
		if err := c.ShouldBindJSON(dst); err != nil {
			respondError(c, appErr.ErrInvalidRequestBody)
			return false
		}
		return true
	}

	if err := json.Unmarshal([]byte(c.PostForm("data")), dst); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return false
	}

	header, err := c.FormFile("image")
	switch {
	case err == nil:
		url, err := a.upload(c.Request.Context(), header)
		if err != nil {
			respondError(c, err)
			return false
		}
		setImage(url)
	case err != http.ErrMissingFile:
		respondError(c, appErr.ErrInvalidRequestBody)
		return false
	}

	if err := binding.Validator.ValidateStruct(dst); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return false
	}
	return true
}

// FetchAllProducts lists every product, archived ones included.
//
//	@Summary		List all products
//	@Description	Includes archived products and variants. Defaults: page 1, limit 20.
//	@Tags			Admin Products
//	@Produce		json
//	@Param			query	query		GetProducts	false	"Pagination"
//	@Success		200		{object}	response.SuccessResponse{data=[]product.AdminProductResponse}
//	@Failure		400		{object}	response.ErrorResponse	"Invalid query"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products [get]
func (a *AdminHandler) FetchAllProducts(c *gin.Context) {
	var query GetProducts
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

	products, count, err := a.Service.GetProductsForAdmin(c.Request.Context(), query.Limit, (query.Page-1)*query.Limit)
	if err != nil {
		respondError(c, err)
		return
	}

	dto := make([]AdminProductResponse, 0, len(products))
	for _, p := range products {
		dto = append(dto, toAdminProductResponse(p))
	}

	c.JSON(http.StatusOK, response.APIResponse[[]AdminProductResponse]{
		Status: "success",
		Data:   &dto,
		Page:   query.Page,
		Limit:  query.Limit,
		Total:  count,
	})
}

// GetProduct handles GET /admin/products/{public_id}.
//
//	@Summary	Get a product
//	@Tags		Admin Products
//	@Produce	json
//	@Param		public_id	path		string	true	"Product id"
//	@Success	200			{object}	response.SuccessResponse{data=product.AdminProductResponse}
//	@Security	BearerAuth
//	@Failure	401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure	403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure	404	{object}	response.ErrorResponse	"Product not found"
//	@Failure	500	{object}	response.ErrorResponse
//	@Router		/admin/products/{public_id} [get]
func (a *AdminHandler) GetProduct(c *gin.Context) {
	product, err := a.Service.GetProductForAdmin(c.Request.Context(), c.Param("public_id"))
	if err != nil {
		respondError(c, err)
		return
	}
	a.respondProduct(c, product, "")
}

// UpdateProduct changes name, description, price, discount or is_active.
//
//	@Summary		Update a product
//	@Description	Changes only the fields sent. Send discount_percentage 0 to remove a discount, is_active true to restore an archived product. The slug does not change.
//	@Tags			Admin Products
//	@Accept			json
//	@Produce		json
//	@Param			public_id	path		string					true	"Product id"
//	@Param			body		body		UpdateProductRequest	true	"Fields to change"
//	@Success		200			{object}	response.SuccessResponse{data=product.AdminProductResponse}
//	@Failure		400			{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Product not found"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products/{public_id} [patch]
func (a *AdminHandler) UpdateProduct(c *gin.Context) {
	var payload UpdateProductRequest
	if err := c.ShouldBindJSON(&payload); err != nil {
		respondError(c, appErr.ErrInvalidRequestBody)
		return
	}

	product, err := a.Service.UpdateProduct(c.Request.Context(), c.Param("public_id"), payload)
	if err != nil {
		respondError(c, err)
		return
	}
	a.respondProduct(c, product, "Product updated")
}

// DeleteProduct archives the product: it disappears from the shop but stays
// in past orders. PATCH it with "is_active": true to bring it back.
//
//	@Summary		Archive a product
//	@Description	Hides the product from the shop; it stays in past orders.
//	@Tags			Admin Products
//	@Produce		json
//	@Param			public_id	path		string	true	"Product id"
//	@Success		200			{object}	response.MessageResponse
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Product not found"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products/{public_id} [delete]
func (a *AdminHandler) DeleteProduct(c *gin.Context) {
	if err := a.Service.ArchiveProduct(c.Request.Context(), c.Param("public_id")); err != nil {
		respondError(c, err)
		return
	}

	c.JSON(http.StatusOK, response.APIResponse[any]{
		Status:  "success",
		Message: "Product archived",
	})
}

// AddVariant takes JSON, or a multipart form with "data" and an "image".
//
//	@Summary		Add a variant
//	@Description	Takes JSON, or a multipart form whose "data" field holds the same JSON and whose "image" field holds an image that sets image_url.
//	@Tags			Admin Products
//	@Accept			json,mpfd
//	@Produce		json
//	@Param			public_id	path		string	true	"Product id"
//	@Param			body		body		Variant	true	"New variant"
//	@Success		200			{object}	response.SuccessResponse{data=product.AdminProductResponse}
//	@Failure		400			{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Product not found"
//	@Failure		409	{object}	response.ErrorResponse	"Variant already exists"
//	@Failure		502	{object}	response.ErrorResponse	"Image upload failed"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products/{public_id}/variants [post]
func (a *AdminHandler) AddVariant(c *gin.Context) {
	var payload Variant
	if !a.bindJSONOrForm(c, &payload, func(url string) { payload.ImageURL = url }) {
		return
	}

	product, err := a.Service.AddVariant(c.Request.Context(), c.Param("public_id"), payload)
	if err != nil {
		respondError(c, err)
		return
	}
	a.respondProduct(c, product, "Variant added")
}

// UpdateVariant takes JSON, or a multipart form with "data" and an optional
// "image" that replaces the variant's image.
//
//	@Summary		Update a variant
//	@Description	Changes only the fields sent. stock_delta is added to the current stock (negative to write off). Takes JSON, or a multipart form whose "data" field holds the same JSON and whose optional "image" field replaces the image.
//	@Tags			Admin Products
//	@Accept			json,mpfd
//	@Produce		json
//	@Param			public_id	path		string					true	"Product id"
//	@Param			variant_id	path		string					true	"Variant id"
//	@Param			body		body		UpdateVariantRequest	true	"Fields to change"
//	@Success		200			{object}	response.SuccessResponse{data=product.AdminProductResponse}
//	@Failure		400			{object}	response.ErrorResponse	"Invalid body"
//	@Security		BearerAuth
//	@Failure		401	{object}	response.ErrorResponse	"Missing or invalid access token"
//	@Failure		403	{object}	response.ErrorResponse	"Not an admin"
//	@Failure		404	{object}	response.ErrorResponse	"Product or variant not found"
//	@Failure		409	{object}	response.ErrorResponse	"Variant already exists or stock would go negative"
//	@Failure		502	{object}	response.ErrorResponse	"Image upload failed"
//	@Failure		500	{object}	response.ErrorResponse
//	@Router			/admin/products/{public_id}/variants/{variant_id} [patch]
func (a *AdminHandler) UpdateVariant(c *gin.Context) {
	var payload UpdateVariantRequest
	if !a.bindJSONOrForm(c, &payload, func(url string) { payload.ImageURL = &url }) {
		return
	}

	product, err := a.Service.UpdateVariant(c.Request.Context(), c.Param("public_id"), c.Param("variant_id"), payload)
	if err != nil {
		respondError(c, err)
		return
	}
	a.respondProduct(c, product, "Variant updated")
}

func (a *AdminHandler) respondProduct(c *gin.Context, product *domain.Product, message string) {
	dto := toAdminProductResponse(*product)
	c.JSON(http.StatusOK, response.APIResponse[AdminProductResponse]{
		Status:  "success",
		Message: message,
		Data:    &dto,
	})
}

func toAdminProductResponse(p domain.Product) AdminProductResponse {
	dto := AdminProductResponse{
		ID:                 p.PublicID,
		Name:               p.Name,
		Description:        p.Description,
		BasePrice:          p.BasePrice / 100,
		DiscountPercentage: p.DiscountPercentage,
		Slug:               p.Slug,
		IsActive:           p.IsActive,
		Variants:           make([]AdminVariantResponse, 0, len(p.Variants)),
	}
	for _, v := range p.Variants {
		dto.Variants = append(dto.Variants, AdminVariantResponse{
			ID:            v.PublicID,
			Color:         v.Color,
			Size:          v.Size,
			ImageURL:      v.ImageURL,
			StockQuantity: v.StockQuantity,
			IsActive:      v.IsActive,
		})
	}
	return dto
}
