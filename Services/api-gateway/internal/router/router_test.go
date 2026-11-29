package router

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/api-gateway/internal/config"
	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

func TestRegisterAddsMediaAndSellerRoutes(t *testing.T) {
	e := echo.New()
	cfg := &config.ApiGateWayConfig{
		AuthServiceURL:         "http://localhost:7700",
		UserServiceURL:         "http://localhost:7701",
		ProductServiceURL:      "http://localhost:7702",
		InventoryServiceURL:    "http://localhost:7703",
		CartServiceURL:         "http://localhost:7704",
		OrderServiceURL:        "http://localhost:7705",
		PaymentServiceURL:      "http://localhost:7706",
		NotificationServiceURL: "http://localhost:7707",
		DeliveryServiceURL:     "http://localhost:7708",
	}
	Register(e, cfg, nil, zap.NewNop())

	wanted := map[string]bool{
		"POST /api/media/images":              false,
		"DELETE /api/media/images":            false,
		"GET /api/seller/profile":             false,
		"POST /api/seller/profile":            false,
		"GET /api/seller/products":            false,
		"POST /api/seller/products":           false,
		"PATCH /api/seller/products/*/status": false,
		"GET /api/seller/offers":              false,
		"POST /api/seller/offers":             false,
		"PATCH /api/seller/offers/*/status":   false,
		"DELETE /api/seller/offers/*":         false,
	}
	for _, route := range e.Routes() {
		key := route.Method + " " + route.Path
		if _, ok := wanted[key]; ok {
			wanted[key] = true
		}
	}
	for route, found := range wanted {
		if !found {
			t.Fatalf("route %s was not registered", route)
		}
	}
}

func TestUpgradeRoleRequiresAuthentication(t *testing.T) {
	e := newTestGateway()
	req := httptest.NewRequest(http.MethodPost, "/api/auth/upgrade-role", nil)
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

func TestSellerRoutesRequireSellerRole(t *testing.T) {
	e := newTestGateway()
	req := httptest.NewRequest(http.MethodGet, "/api/seller/profile", nil)
	req.Header.Set("Authorization", "Bearer "+signedTestToken(t, "user"))
	rec := httptest.NewRecorder()

	e.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusForbidden)
	}
}

func newTestGateway() *echo.Echo {
	e := echo.New()
	cfg := &config.ApiGateWayConfig{
		AuthServiceURL:         "http://localhost:7700",
		UserServiceURL:         "http://localhost:7701",
		ProductServiceURL:      "http://localhost:7702",
		InventoryServiceURL:    "http://localhost:7703",
		CartServiceURL:         "http://localhost:7704",
		OrderServiceURL:        "http://localhost:7705",
		PaymentServiceURL:      "http://localhost:7706",
		NotificationServiceURL: "http://localhost:7707",
		DeliveryServiceURL:     "http://localhost:7708",
		JWTSecret:              "test-secret",
	}
	Register(e, cfg, nil, zap.NewNop())
	return e
}

func signedTestToken(t *testing.T, role string) string {
	t.Helper()
	claims := jwt.MapClaims{
		"sub":  "11111111-1111-4111-8111-111111111111",
		"role": role,
		"jti":  "test-jti",
		"exp":  time.Now().Add(time.Hour).Unix(),
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte("test-secret"))
	if err != nil {
		t.Fatalf("sign token: %v", err)
	}
	return token
}
