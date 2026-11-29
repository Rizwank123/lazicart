package router

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/handler"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

type routerSellerService struct {
	models.SellerService
}

func (s *routerSellerService) GetProfile(context.Context, uuid.UUID) (models.Seller, error) {
	return models.Seller{
		Base:         models.Base{ID: uuid.Must(uuid.NewV4())},
		BusinessName: "Seller",
		IsActive:     true,
	}, nil
}

func TestSellerRouterRejectsUnsignedGatewayIdentity(t *testing.T) {
	e := echo.New()
	sellerHandler := handler.NewSellerHandler(&routerSellerService{})
	NewSellerRouter(sellerHandler, "shared-secret").RegisterRoutes(e)

	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	req.Header.Set(identity.HeaderUserID, "11111111-1111-4111-8111-111111111111")
	req.Header.Set(identity.HeaderUserRole, "seller")
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestSellerRouterAcceptsSignedGatewayIdentity(t *testing.T) {
	e := echo.New()
	sellerHandler := handler.NewSellerHandler(&routerSellerService{})
	NewSellerRouter(sellerHandler, "shared-secret").RegisterRoutes(e)

	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	identity.SignHeaders(
		req.Header,
		"shared-secret",
		"11111111-1111-4111-8111-111111111111",
		"seller",
		"session-id",
		time.Now(),
	)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
}
