package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/Rizwank123/LahziCart/shared/response"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

type ProductHandler struct {
	service       models.ProductService
	maxUploadSize int64
}

func NewProductHandler(service models.ProductService, maxUploadSizes ...int64) *ProductHandler {
	maxUploadSize := int64(10 << 20)
	if len(maxUploadSizes) > 0 && maxUploadSizes[0] > 0 {
		maxUploadSize = maxUploadSizes[0]
	}
	return &ProductHandler{service: service, maxUploadSize: maxUploadSize}
}

func (h *ProductHandler) CreateProduct(c echo.Context) error {
	if err := requireCatalogAdmin(c); err != nil {
		return err
	}
	var in models.CreateProductInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	product, err := h.service.SaveProduct(in)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("product created", product))
}

func (h *ProductHandler) GetProduct(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	product, err := h.service.GetProductByID(id)
	if err != nil || !product.IsActive {
		return c.JSON(http.StatusNotFound, response.Error("product not found"))
	}
	return c.JSON(http.StatusOK, response.Success("product found", product))
}

func (h *ProductHandler) ListProducts(c echo.Context) error {
	limit := queryInt(c, "limit", 20)
	page := queryInt(c, "page", 1)
	products, total, err := h.service.GetProducts(limit, page)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to list products"))
	}
	return c.JSON(http.StatusOK, response.SuccessWithPagination("products found", products, map[string]interface{}{
		"total": total,
		"page":  page,
		"limit": limit,
	}))
}

func (h *ProductHandler) UpdateProduct(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	if err := h.requireProductOwner(c, id); err != nil {
		return err
	}
	var in models.UpdateProductInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	product, err := h.service.UpdateProduct(id, in)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, response.Success("product updated", product))
}

func (h *ProductHandler) DeleteProduct(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	if err := h.requireProductOwner(c, id); err != nil {
		return err
	}
	if err := h.service.DeleteProdduct(id); err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to delete product"))
	}
	return c.JSON(http.StatusOK, response.Success("product deleted", nil))
}

func (h *ProductHandler) CreateReview(c echo.Context) error {
	var in models.CreateReviewInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	// A review can only be written for the authenticated caller.
	if err := identity.RequireOwnershipUUID(c, in.UserID); err != nil {
		return err
	}
	if err := h.requireActiveProduct(c, in.ProductID); err != nil {
		return err
	}
	product, err := h.service.SaveReview(in)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("review created", product))
}

func (h *ProductHandler) ListReviews(c echo.Context) error {
	productID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	if err := h.requireActiveProduct(c, productID); err != nil {
		return err
	}
	reviews, err := h.service.FindReviewForProduct(productID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to list reviews"))
	}
	return c.JSON(http.StatusOK, response.Success("reviews found", reviews))
}

func (h *ProductHandler) UpdateReview(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid review id"))
	}
	// Only the author of a review may change it.
	if err := h.requireReviewOwner(c, id); err != nil {
		return err
	}
	var in models.UpdateReviewInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	review, err := h.service.UpdateReview(id, in)
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, response.Success("review updated", review))
}

func (h *ProductHandler) DeleteReview(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid review id"))
	}
	// Only the author of a review may delete it.
	if err := h.requireReviewOwner(c, id); err != nil {
		return err
	}
	if err := h.service.DeleteReview(id); err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to delete review"))
	}
	return c.JSON(http.StatusOK, response.Success("review deleted", nil))
}

// requireReviewOwner rejects the request when the caller did not write the
// review. Requests that did not come through the gateway are not affected.
func (h *ProductHandler) requireReviewOwner(c echo.Context, id uuid.UUID) error {
	review, err := h.service.GetReviewByID(id)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "review not found")
	}
	if err := identity.RequireOwnershipUUID(c, review.UserID); err != nil {
		return err
	}
	return nil
}

func (h *ProductHandler) CreateImage(c echo.Context) error {
	var in models.CreateProductImageInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	ownerID, _ := productMediaOwnerID(c)
	in.MediaOwnerID = ownerID
	in.MediaAdmin = identity.CallerRole(c) == "admin"
	if err := h.requireProductOwner(c, in.ProductID); err != nil {
		return err
	}
	image, err := h.service.SaveProductImage(in)
	if err != nil {
		return productImageError(c, err, "failed to create product image")
	}
	return c.JSON(http.StatusCreated, response.Success("product image created", image))
}

func (h *ProductHandler) UploadImage(c echo.Context) error {
	productID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	if err := h.requireProductOwner(c, productID); err != nil {
		return err
	}

	limitUploadBody(c, h.maxUploadSize)
	defer cleanupMultipartFiles(c)
	image, err := bindUploadedImage(c, "file", h.maxUploadSize)
	if err != nil {
		if isUploadTooLarge(err) {
			return c.JSON(http.StatusRequestEntityTooLarge, response.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	defer image.Source.Close()

	thumbnail, err := bindOptionalUploadedImage(c, "thumbnail", h.maxUploadSize)
	if err != nil {
		if isUploadTooLarge(err) {
			return c.JSON(http.StatusRequestEntityTooLarge, response.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	if thumbnail != nil {
		defer thumbnail.Source.Close()
	}

	in := models.UploadProductImageInput{
		ProductID:        productID,
		Image:            image.Reader,
		ImageSize:        image.Size,
		ImageContentType: image.ContentType,
		ImageExtension:   image.Extension,
		IsPrimary:        formBool(c, "is_primary"),
		DisplayOrder:     formInt(c, "display_order", 0),
	}
	if thumbnail != nil {
		in.Thumbnail = thumbnail.Reader
		in.ThumbnailSize = thumbnail.Size
		in.ThumbnailContentType = thumbnail.ContentType
		in.ThumbnailExtension = thumbnail.Extension
	}

	created, err := h.service.UploadProductImage(c.Request().Context(), in)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("product image uploaded", created))
}

func (h *ProductHandler) ReplaceImage(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid image id"))
	}
	if err := h.requireImageOwner(c, id); err != nil {
		return err
	}

	limitUploadBody(c, h.maxUploadSize)
	defer cleanupMultipartFiles(c)
	image, err := bindUploadedImage(c, "file", h.maxUploadSize)
	if err != nil {
		if isUploadTooLarge(err) {
			return c.JSON(http.StatusRequestEntityTooLarge, response.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	defer image.Source.Close()

	thumbnail, err := bindOptionalUploadedImage(c, "thumbnail", h.maxUploadSize)
	if err != nil {
		if isUploadTooLarge(err) {
			return c.JSON(http.StatusRequestEntityTooLarge, response.Error(err.Error()))
		}
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
	if thumbnail != nil {
		defer thumbnail.Source.Close()
	}

	in := models.ReplaceProductImageInput{
		Image:            image.Reader,
		ImageSize:        image.Size,
		ImageContentType: image.ContentType,
		ImageExtension:   image.Extension,
	}
	if value, ok := formOptionalBool(c, "is_primary"); ok {
		in.IsPrimary = &value
	}
	if value, ok := formOptionalInt(c, "display_order"); ok {
		in.DisplayOrder = &value
	}
	if thumbnail != nil {
		in.Thumbnail = thumbnail.Reader
		in.ThumbnailSize = thumbnail.Size
		in.ThumbnailContentType = thumbnail.ContentType
		in.ThumbnailExtension = thumbnail.Extension
	}

	updated, err := h.service.ReplaceProductImage(c.Request().Context(), id, in)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error(err.Error()))
	}
	return c.JSON(http.StatusOK, response.Success("product image replaced", updated))
}

func (h *ProductHandler) ListImages(c echo.Context) error {
	productID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	if err := h.requireActiveProduct(c, productID); err != nil {
		return err
	}
	images, err := h.service.FindProductImagesByProductId(productID)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to list images"))
	}
	return c.JSON(http.StatusOK, response.Success("images found", images))
}

func (h *ProductHandler) UpdateImage(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid image id"))
	}
	if err := h.requireImageOwner(c, id); err != nil {
		return err
	}
	var in models.UpdateProductImageInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	ownerID, _ := productMediaOwnerID(c)
	in.MediaOwnerID = ownerID
	in.MediaAdmin = identity.CallerRole(c) == "admin"
	image, err := h.service.UpdateProductImage(id, in)
	if err != nil {
		return productImageError(c, err, "failed to update product image")
	}
	return c.JSON(http.StatusOK, response.Success("product image updated", image))
}

func (h *ProductHandler) DeleteImage(c echo.Context) error {
	id, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid image id"))
	}
	if err := h.requireImageOwner(c, id); err != nil {
		return err
	}
	if err := h.service.DeleteProductImage(id); err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to delete image"))
	}
	return c.JSON(http.StatusOK, response.Success("product image deleted", nil))
}

func productImageError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, models.ErrMediaObjectForbidden):
		return c.JSON(http.StatusForbidden, response.Error(err.Error()))
	case errors.Is(err, models.ErrMediaObjectNotFound):
		return c.JSON(http.StatusNotFound, response.Error(err.Error()))
	default:
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	}
}

func (h *ProductHandler) requireActiveProduct(c echo.Context, productID uuid.UUID) error {
	product, err := h.service.GetProductByID(productID)
	if err != nil || !product.IsActive {
		return echo.NewHTTPError(http.StatusNotFound, "product not found")
	}
	return nil
}

func productMediaOwnerID(c echo.Context) (*uuid.UUID, bool) {
	ownerID, err := uuid.FromString(identity.CallerID(c))
	if err != nil {
		return nil, false
	}
	return &ownerID, true
}

func requireCatalogAdmin(c echo.Context) error {
	if identity.CallerRole(c) == "admin" {
		return nil
	}
	return echo.NewHTTPError(http.StatusForbidden, "the admin role is required")
}

func (h *ProductHandler) requireProductOwner(c echo.Context, productID uuid.UUID) error {
	if identity.CallerRole(c) == "admin" {
		return nil
	}
	if identity.CallerRole(c) != "seller" {
		return echo.NewHTTPError(http.StatusForbidden, "the seller role is required")
	}
	callerID, err := uuid.FromString(identity.CallerID(c))
	if err != nil {
		return echo.NewHTTPError(http.StatusUnauthorized, "authenticated user is required")
	}
	ownerID, err := h.service.GetProductOwnerID(c.Request().Context(), productID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "product not found")
	}
	if ownerID != callerID {
		return echo.NewHTTPError(http.StatusForbidden, "you cannot manage another seller's product")
	}
	return nil
}

func (h *ProductHandler) requireImageOwner(c echo.Context, imageID uuid.UUID) error {
	if identity.CallerRole(c) == "admin" {
		return nil
	}
	image, err := h.service.FindProductImageByID(c.Request().Context(), imageID)
	if err != nil {
		return echo.NewHTTPError(http.StatusNotFound, "image not found")
	}
	return h.requireProductOwner(c, image.ProductID)
}

func formBool(c echo.Context, name string) bool {
	value, err := strconv.ParseBool(c.FormValue(name))
	return err == nil && value
}

func formOptionalBool(c echo.Context, name string) (bool, bool) {
	raw := c.FormValue(name)
	if raw == "" {
		return false, false
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return false, false
	}
	return value, true
}

func formOptionalInt(c echo.Context, name string) (int, bool) {
	raw := c.FormValue(name)
	if raw == "" {
		return 0, false
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

func formInt(c echo.Context, name string, fallback int) int {
	raw := c.FormValue(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return fallback
	}
	return value
}

func queryInt(c echo.Context, name string, fallback int) int {
	raw := c.QueryParam(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}
