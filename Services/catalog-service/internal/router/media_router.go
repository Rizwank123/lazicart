package router

import (
	"github.com/Rizwank123/LahziCart/catalog-service/internal/handler"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/labstack/echo/v4"
)

type MediaRouter struct {
	handler        *handler.MediaHandler
	identitySecret string
}

func NewMediaRouter(handler *handler.MediaHandler, identitySecrets ...string) *MediaRouter {
	identitySecret := ""
	if len(identitySecrets) > 0 {
		identitySecret = identitySecrets[0]
	}
	return &MediaRouter{handler: handler, identitySecret: identitySecret}
}

func (r *MediaRouter) RegisterRoutes(e *echo.Echo) {
	verified := identity.VerificationMiddleware(r.identitySecret)
	e.POST("/media/images", r.handler.UploadImage, verified)
	e.DELETE("/media/images", r.handler.DeleteImage, verified)
}
