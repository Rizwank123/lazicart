package router

import (
	"github.com/Rizwank123/LahziCart/catalog-service/internal/handler"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/labstack/echo/v4"
)

type SellerRouter struct {
	handler        *handler.SellerHandler
	identitySecret string
}

func NewSellerRouter(handler *handler.SellerHandler, identitySecrets ...string) *SellerRouter {
	identitySecret := ""
	if len(identitySecrets) > 0 {
		identitySecret = identitySecrets[0]
	}
	return &SellerRouter{handler: handler, identitySecret: identitySecret}
}

func (r *SellerRouter) RegisterRoutes(e *echo.Echo) {
	group := e.Group("/seller", identity.VerificationMiddleware(r.identitySecret))
	group.GET("/profile", r.handler.GetProfile)
	group.POST("/profile", r.handler.CreateProfile)

	group.GET("/products", r.handler.ListProducts)
	group.POST("/products", r.handler.CreateProduct)
	group.PATCH("/products/:id/status", r.handler.SetProductStatus)

	group.GET("/offers", r.handler.ListOffers)
	group.POST("/offers", r.handler.CreateOffer)
	group.PATCH("/offers/:id/status", r.handler.SetOfferStatus)
	group.DELETE("/offers/:id", r.handler.DeleteOffer)
}
