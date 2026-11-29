package identity

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

func TestSignAndVerifyHeaders(t *testing.T) {
	headers := http.Header{}
	now := time.Now()
	SignHeaders(headers, "shared-secret", "11111111-1111-4111-8111-111111111111", "seller", "session-id", now)

	if !VerifyHeaders(headers, "shared-secret", now) {
		t.Fatal("VerifyHeaders() rejected a valid assertion")
	}
	if VerifyHeaders(headers, "wrong-secret", now) {
		t.Fatal("VerifyHeaders() accepted the wrong secret")
	}
}

func TestVerifyHeadersRejectsForgeryAndExpiredAssertions(t *testing.T) {
	headers := http.Header{}
	now := time.Now()
	SignHeaders(headers, "shared-secret", "11111111-1111-4111-8111-111111111111", "seller", "session-id", now)

	headers.Set(HeaderUserRole, "admin")
	if VerifyHeaders(headers, "shared-secret", now) {
		t.Fatal("VerifyHeaders() accepted a modified role")
	}

	headers = http.Header{}
	SignHeaders(headers, "shared-secret", "11111111-1111-4111-8111-111111111111", "seller", "session-id", now.Add(-2*time.Minute))
	if VerifyHeaders(headers, "shared-secret", now) {
		t.Fatal("VerifyHeaders() accepted an expired assertion")
	}
}

func TestVerificationMiddlewareRejectsUnsignedIdentity(t *testing.T) {
	e := echo.New()
	req := httptest.NewRequest(http.MethodGet, "/seller/profile", nil)
	req.Header.Set(HeaderUserID, "11111111-1111-4111-8111-111111111111")
	req.Header.Set(HeaderUserRole, "admin")
	rec := httptest.NewRecorder()
	ctx := e.NewContext(req, rec)

	handler := VerificationMiddleware("shared-secret")(func(c echo.Context) error {
		return c.NoContent(http.StatusNoContent)
	})
	err := handler(ctx)
	if err == nil {
		t.Fatal("VerificationMiddleware() accepted an unsigned identity")
	}
	httpError, ok := err.(*echo.HTTPError)
	if !ok || httpError.Code != http.StatusUnauthorized {
		t.Fatalf("error = %#v, want HTTP 401", err)
	}
}
