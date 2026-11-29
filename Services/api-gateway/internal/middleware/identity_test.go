package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
)

func TestIdentityMiddlewareDefaultsMissingRoleToUser(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/carts/user-id", nil)
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)
	ctx.Set("user", jwt.MapClaims{
		"sub": "authenticated-user",
		"jti": "session-id",
	})

	var gotRole string
	handler := IdentityMiddlewareWithSecret("shared-secret")(func(c echo.Context) error {
		gotRole = identity.CallerRole(c)
		return c.NoContent(http.StatusNoContent)
	})
	if err := handler(ctx); err != nil {
		t.Fatalf("IdentityMiddleware() error = %v", err)
	}
	if gotRole != "user" {
		t.Fatalf("caller role = %q, want user", gotRole)
	}
	if !identity.VerifyHeaders(req.Header, "shared-secret", time.Now()) {
		t.Fatal("injected identity assertion is not valid")
	}
}

func TestIdentityMiddlewareReplacesForgedIdentityHeaders(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	req.Header.Set(identity.HeaderUserID, "forged-user")
	req.Header.Set(identity.HeaderUserRole, "admin")
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)
	ctx.Set("user", jwt.MapClaims{
		"sub":  "authenticated-user",
		"role": "seller",
		"jti":  "session-id",
	})

	var gotID, gotRole, gotJTI string
	handler := IdentityMiddlewareWithSecret("shared-secret")(func(c echo.Context) error {
		gotID = identity.CallerID(c)
		gotRole = identity.CallerRole(c)
		gotJTI = identity.CallerJTI(c)
		return c.NoContent(http.StatusNoContent)
	})
	if err := handler(ctx); err != nil {
		t.Fatalf("IdentityMiddleware() error = %v", err)
	}

	if gotID != "authenticated-user" {
		t.Fatalf("caller id = %q, want authenticated-user", gotID)
	}
	if gotRole != "seller" {
		t.Fatalf("caller role = %q, want seller", gotRole)
	}
	if gotJTI != "session-id" {
		t.Fatalf("caller jti = %q, want session-id", gotJTI)
	}
	if !identity.VerifyHeaders(req.Header, "shared-secret", time.Now()) {
		t.Fatal("injected identity assertion is not valid")
	}
}
