package handler

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/service"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/Rizwank123/LahziCart/shared/response"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

const (
	maxSellerPageSize = 100
	maxSellerPage     = 100_000
)

type SellerHandler struct {
	service models.SellerService
}

func NewSellerHandler(service models.SellerService) *SellerHandler {
	return &SellerHandler{service: service}
}

func (h *SellerHandler) GetProfile(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	seller, err := h.service.GetProfile(c.Request().Context(), userID)
	if errors.Is(err, service.ErrSellerNotFound) {
		return c.JSON(http.StatusNotFound, response.Error(err.Error()))
	}
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error("failed to load seller profile"))
	}
	return c.JSON(http.StatusOK, response.Success("seller profile found", seller))
}

func (h *SellerHandler) CreateProfile(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	var in models.CreateSellerProfileInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	seller, err := h.service.CreateProfile(c.Request().Context(), userID, in)
	if err != nil {
		return sellerError(c, err, "failed to create seller profile")
	}
	return c.JSON(http.StatusCreated, response.Success("seller profile created", seller))
}

func (h *SellerHandler) ListProducts(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	limit := sellerQueryInt(c, "limit", 20)
	page := sellerQueryInt(c, "page", 1)
	if limit > maxSellerPageSize {
		limit = maxSellerPageSize
	}
	if page > maxSellerPage {
		page = maxSellerPage
	}
	products, total, err := h.service.ListProducts(c.Request().Context(), userID, limit, page, sellerRequestIsAdmin(c))
	if err != nil {
		return sellerError(c, err, "failed to list seller products")
	}
	return c.JSON(http.StatusOK, response.SuccessWithPagination("seller products found", products, map[string]interface{}{
		"total": total,
		"page":  page,
		"limit": limit,
	}))
}

func (h *SellerHandler) CreateProduct(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	var in models.CreateSellerProductInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	product, err := h.service.CreateProduct(c.Request().Context(), userID, in)
	if err != nil {
		return sellerError(c, err, "failed to create seller product")
	}
	return c.JSON(http.StatusCreated, response.Success("seller product created", product))
}

func (h *SellerHandler) SetProductStatus(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	productID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid product id"))
	}
	var in models.UpdateStatusInput
	if err := c.Bind(&in); err != nil || in.IsActive == nil {
		return c.JSON(http.StatusBadRequest, response.Error("is_active is required"))
	}
	product, err := h.service.SetProductStatus(c.Request().Context(), userID, productID, *in.IsActive, sellerRequestIsAdmin(c))
	if err != nil {
		return sellerError(c, err, "failed to update product status")
	}
	return c.JSON(http.StatusOK, response.Success("product status updated", product))
}

func (h *SellerHandler) ListOffers(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	limit := sellerQueryInt(c, "limit", 20)
	page := sellerQueryInt(c, "page", 1)
	if limit > maxSellerPageSize {
		limit = maxSellerPageSize
	}
	if page > maxSellerPage {
		page = maxSellerPage
	}
	offers, total, err := h.service.ListOffers(c.Request().Context(), userID, limit, page, sellerRequestIsAdmin(c))
	if err != nil {
		return sellerError(c, err, "failed to list seller offers")
	}
	return c.JSON(http.StatusOK, response.SuccessWithPagination("seller offers found", offers, map[string]interface{}{
		"total": total,
		"page":  page,
		"limit": limit,
	}))
}

func (h *SellerHandler) CreateOffer(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	var in models.CreateProductOfferInput
	if err := c.Bind(&in); err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid request"))
	}
	offer, err := h.service.CreateOffer(c.Request().Context(), userID, in, sellerRequestIsAdmin(c))
	if err != nil {
		return sellerError(c, err, "failed to create product offer")
	}
	return c.JSON(http.StatusCreated, response.Success("product offer created", offer))
}

func (h *SellerHandler) SetOfferStatus(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	offerID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid offer id"))
	}
	var in models.UpdateStatusInput
	if err := c.Bind(&in); err != nil || in.IsActive == nil {
		return c.JSON(http.StatusBadRequest, response.Error("is_active is required"))
	}
	offer, err := h.service.SetOfferStatus(c.Request().Context(), userID, offerID, *in.IsActive, sellerRequestIsAdmin(c))
	if err != nil {
		return sellerError(c, err, "failed to update offer status")
	}
	return c.JSON(http.StatusOK, response.Success("offer status updated", offer))
}

func (h *SellerHandler) DeleteOffer(c echo.Context) error {
	if err := requireSellerRole(c); err != nil {
		return err
	}
	userID, ok := sellerUserID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}
	offerID, err := uuid.FromString(c.Param("id"))
	if err != nil {
		return c.JSON(http.StatusBadRequest, response.Error("invalid offer id"))
	}
	if err := h.service.DeleteOffer(c.Request().Context(), userID, offerID, sellerRequestIsAdmin(c)); err != nil {
		return sellerError(c, err, "failed to delete offer")
	}
	return c.NoContent(http.StatusNoContent)
}

func sellerRequestIsAdmin(c echo.Context) bool {
	return identity.CallerRole(c) == "admin"
}

func requireSellerRole(c echo.Context) error {
	switch identity.CallerRole(c) {
	case "seller", "admin":
		return nil
	default:
		return echo.NewHTTPError(http.StatusForbidden, "the seller role is required")
	}
}

func sellerUserID(c echo.Context) (uuid.UUID, bool) {
	userID, err := uuid.FromString(identity.CallerID(c))
	return userID, err == nil
}

func sellerQueryInt(c echo.Context, name string, fallback int) int {
	value, err := strconv.Atoi(c.QueryParam(name))
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func sellerError(c echo.Context, err error, fallback string) error {
	switch {
	case errors.Is(err, service.ErrSellerProfileRequired),
		errors.Is(err, service.ErrInvalidSellerInput):
		return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
	case errors.Is(err, service.ErrSellerInactive):
		return c.JSON(http.StatusForbidden, response.Error(err.Error()))
	case errors.Is(err, service.ErrSellerNotFound),
		errors.Is(err, service.ErrProductNotFound),
		errors.Is(err, service.ErrOfferNotFound):
		return c.JSON(http.StatusNotFound, response.Error(err.Error()))
	default:
		return c.JSON(http.StatusInternalServerError, response.Error(fallback))
	}
}
