package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
)

func TestRequireRole(t *testing.T) {
	tests := []struct {
		name       string
		role       string
		wantStatus int
	}{
		{name: "seller accepted", role: "seller", wantStatus: http.StatusNoContent},
		{name: "admin accepted", role: "admin", wantStatus: http.StatusNoContent},
		{name: "user rejected", role: "user", wantStatus: http.StatusForbidden},
		{name: "missing role rejected", role: "", wantStatus: http.StatusForbidden},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			e := echo.New()
			req := httptest.NewRequest(http.MethodGet, "/seller", nil)
			rec := httptest.NewRecorder()
			ctx := e.NewContext(req, rec)
			claims := jwt.MapClaims{"sub": "user-id"}
			if test.role != "" {
				claims["role"] = test.role
			}
			ctx.Set("user", claims)

			handler := RequireRole("seller", "admin")(func(c echo.Context) error {
				return c.NoContent(http.StatusNoContent)
			})
			if err := handler(ctx); err != nil {
				e.HTTPErrorHandler(err, ctx)
			}

			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, test.wantStatus)
			}
		})
	}
}
