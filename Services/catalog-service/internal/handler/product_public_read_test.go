package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

type publicReadProductService struct {
	models.ProductService
	product models.Product
}

func (s *publicReadProductService) GetProductByID(uuid.UUID) (models.Product, error) {
	return s.product, nil
}

func TestInactiveProductPublicSubroutesReturnNotFound(t *testing.T) {
	productID := uuid.Must(uuid.NewV4())
	handler := NewProductHandler(&publicReadProductService{product: models.Product{
		Base:     models.Base{ID: productID},
		IsActive: false,
	}})

	for _, route := range []struct {
		method string
		path   string
		invoke func(echo.Context) error
	}{
		{method: http.MethodGet, path: "/products/" + productID.String() + "/images", invoke: handler.ListImages},
		{method: http.MethodGet, path: "/products/" + productID.String() + "/reviews", invoke: handler.ListReviews},
	} {
		t.Run(route.method+route.path, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(route.method, route.path, nil)
			rec := httptest.NewRecorder()
			ctx := e.NewContext(req, rec)
			ctx.SetParamNames("id")
			ctx.SetParamValues(productID.String())

			if err := route.invoke(ctx); err != nil {
				e.HTTPErrorHandler(err, ctx)
			}
			if rec.Code != http.StatusNotFound {
				t.Fatalf("status = %d, want %d", rec.Code, http.StatusNotFound)
			}
		})
	}
}
