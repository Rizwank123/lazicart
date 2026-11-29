package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

func TestSellerHandlerRequiresSellerRole(t *testing.T) {
	e := echo.New()
	handler := NewSellerHandler(&roleOnlySellerService{})
	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	req.Header.Set(identity.HeaderUserID, "11111111-1111-4111-8111-111111111111")
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	if err := handler.GetProfile(ctx); err != nil {
		e.HTTPErrorHandler(err, ctx)
	}
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func TestSellerHandlerAcceptsAuthenticatedSeller(t *testing.T) {
	e := echo.New()
	handler := NewSellerHandler(&roleOnlySellerService{})
	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	req.Header.Set(identity.HeaderUserID, "11111111-1111-4111-8111-111111111111")
	req.Header.Set(identity.HeaderUserRole, "seller")
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	if err := handler.GetProfile(ctx); err != nil {
		t.Fatalf("GetProfile() error = %v", err)
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
}

type roleOnlySellerService struct {
	models.SellerService
}

func (s *roleOnlySellerService) GetProfile(_ context.Context, _ uuid.UUID) (models.Seller, error) {
	return models.Seller{
		Base:   models.Base{ID: uuid.Must(uuid.NewV4())},
		UserID: uuid.Must(uuid.NewV4()),
	}, nil
}
