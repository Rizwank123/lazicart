package handler

import (
	"errors"
	"net/http"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/Rizwank123/LahziCart/shared/response"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

type MediaHandler struct {
	service       models.MediaService
	maxUploadSize int64
}

func NewMediaHandler(service models.MediaService, maxUploadSizes ...int64) *MediaHandler {
	maxUploadSize := int64(10 << 20)
	if len(maxUploadSizes) > 0 && maxUploadSizes[0] > 0 {
		maxUploadSize = maxUploadSizes[0]
	}
	return &MediaHandler{service: service, maxUploadSize: maxUploadSize}
}

func (h *MediaHandler) UploadImage(c echo.Context) error {
	ownerID, ok := mediaOwnerID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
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

	uploaded, err := h.service.UploadImage(c.Request().Context(), models.UploadMediaImageInput{
		OwnerID:     ownerID,
		Folder:      c.FormValue("folder"),
		Image:       image.Reader,
		ImageSize:   image.Size,
		ContentType: image.ContentType,
		Extension:   image.Extension,
	})
	if err != nil {
		return c.JSON(http.StatusInternalServerError, response.Error(err.Error()))
	}
	return c.JSON(http.StatusCreated, response.Success("image uploaded", uploaded))
}

func mediaOwnerID(c echo.Context) (string, bool) {
	ownerID := identity.CallerID(c)
	if _, err := uuid.FromString(ownerID); err != nil {
		return "", false
	}
	return ownerID, true
}

func (h *MediaHandler) DeleteImage(c echo.Context) error {
	ownerID, ok := mediaOwnerID(c)
	if !ok {
		return c.JSON(http.StatusUnauthorized, response.Error("authenticated user is required"))
	}

	var in struct {
		Key string `json:"key"`
	}
	if err := c.Bind(&in); err != nil || in.Key == "" {
		return c.JSON(http.StatusBadRequest, response.Error("key is required"))
	}
	if err := h.service.DeleteImage(c.Request().Context(), in.Key, ownerID); err != nil {
		switch {
		case errors.Is(err, models.ErrMediaObjectNotFound):
			return c.JSON(http.StatusNotFound, response.Error(err.Error()))
		case errors.Is(err, models.ErrMediaObjectReferenced):
			return c.JSON(http.StatusConflict, response.Error(err.Error()))
		case errors.Is(err, models.ErrInvalidMediaObject):
			return c.JSON(http.StatusBadRequest, response.Error(err.Error()))
		default:
			return c.JSON(http.StatusInternalServerError, response.Error("failed to delete media object"))
		}
	}
	return c.NoContent(http.StatusNoContent)
}
