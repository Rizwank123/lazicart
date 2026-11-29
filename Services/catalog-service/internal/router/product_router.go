package router

import (
	"github.com/Rizwank123/LahziCart/catalog-service/internal/handler"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/labstack/echo/v4"
)

type ProductRouter struct {
	handler        *handler.ProductHandler
	identitySecret string
}

func NewProductRouter(handler *handler.ProductHandler, identitySecrets ...string) *ProductRouter {
	identitySecret := ""
	if len(identitySecrets) > 0 {
		identitySecret = identitySecrets[0]
	}
	return &ProductRouter{handler: handler, identitySecret: identitySecret}
}

func (r *ProductRouter) RegisterRoutes(e *echo.Echo) {
	verified := identity.VerificationMiddleware(r.identitySecret)

	e.GET("/products", r.handler.ListProducts)
	e.GET("/products/:id", r.handler.GetProduct)
	e.GET("/products/:id/reviews", r.handler.ListReviews)
	e.GET("/products/:id/images", r.handler.ListImages)

	e.POST("/products", r.handler.CreateProduct, verified)
	e.PUT("/products/:id", r.handler.UpdateProduct, verified)
	e.DELETE("/products/:id", r.handler.DeleteProduct, verified)

	e.POST("/products/reviews", r.handler.CreateReview, verified)
	e.PUT("/products/reviews/:id", r.handler.UpdateReview, verified)
	e.DELETE("/products/reviews/:id", r.handler.DeleteReview, verified)

	e.POST("/products/images", r.handler.CreateImage, verified)
	e.POST("/products/:id/images", r.handler.UploadImage, verified)
	e.PUT("/products/images/:id", r.handler.UpdateImage, verified)
	e.PUT("/products/images/:id/upload", r.handler.ReplaceImage, verified)
	e.DELETE("/products/images/:id", r.handler.DeleteImage, verified)
}
