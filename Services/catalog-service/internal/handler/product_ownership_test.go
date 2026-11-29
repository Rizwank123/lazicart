package handler

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/models"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/gofrs/uuid/v5"
	"github.com/labstack/echo/v4"
)

type ownershipProductService struct {
	models.ProductService
	ownerID uuid.UUID
}

func (s *ownershipProductService) GetProductOwnerID(context.Context, uuid.UUID) (uuid.UUID, error) {
	return s.ownerID, nil
}

func TestRequireProductOwner(t *testing.T) {
	ownerID := uuid.Must(uuid.NewV4())
	otherID := uuid.Must(uuid.NewV4())
	productID := uuid.Must(uuid.NewV4())
	handler := NewProductHandler(&ownershipProductService{ownerID: ownerID})

	tests := []struct {
		name       string
		callerID   uuid.UUID
		role       string
		wantStatus int
	}{
		{name: "owner accepted", callerID: ownerID, role: "seller", wantStatus: 200},
		{name: "other seller rejected", callerID: otherID, role: "seller", wantStatus: 403},
		{name: "admin accepted", callerID: otherID, role: "admin", wantStatus: 200},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest("GET", "/products/"+productID.String(), nil)
			req.Header.Set(identity.HeaderUserID, test.callerID.String())
			req.Header.Set(identity.HeaderUserRole, test.role)
			rec := httptest.NewRecorder()
			ctx := e.NewContext(req, rec)

			err := handler.requireProductOwner(ctx, productID)
			if err != nil {
				e.HTTPErrorHandler(err, ctx)
			}
			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, test.wantStatus)
			}
		})
	}
}
