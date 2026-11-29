package middleware

import (
	"net/http"
	"strings"

	"github.com/golang-jwt/jwt/v5"
	"github.com/labstack/echo/v4"
)

// RequireRole rejects a request unless the verified JWT carries one of the
// accepted roles. The role is read from the signed token, never from a
// client-supplied header.
func RequireRole(roles ...string) echo.MiddlewareFunc {
	accepted := make(map[string]struct{}, len(roles))
	for _, role := range roles {
		role = strings.ToLower(strings.TrimSpace(role))
		if role != "" {
			accepted[role] = struct{}{}
		}
	}

	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			claims, ok := c.Get("user").(jwt.MapClaims)
			if !ok {
				return echo.NewHTTPError(http.StatusUnauthorized, "missing token claims")
			}
			role, _ := claims["role"].(string)
			role = strings.ToLower(strings.TrimSpace(role))
			if _, ok := accepted[role]; !ok {
				return echo.NewHTTPError(http.StatusForbidden, "the requested role is required")
			}
			return next(c)
		}
	}
}
