package router

import (
	"github.com/Rizwank123/LahziCart/auth-service/internal/handler"
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/labstack/echo/v4"
)

type AuthRouter struct {
	h              handler.AuthHandler
	identitySecret string
}

func NewAuthRouter(h handler.AuthHandler, identitySecrets ...string) AuthRouter {
	identitySecret := ""
	if len(identitySecrets) > 0 {
		identitySecret = identitySecrets[0]
	}
	return AuthRouter{h: h, identitySecret: identitySecret}
}

func (r *AuthRouter) RegisterRoutes(e *echo.Echo) {
	e.POST("/register", r.h.Register)
	e.POST("/login", r.h.Login)
	e.POST("/send-otp", r.h.SendOtp)
	e.POST("/login-with-phone", r.h.LoginWithPhone)
	e.POST("/refresh-token", r.h.RefreshToken)
	e.POST("/upgrade-role", r.h.UpgradeToSeller, identity.VerificationMiddleware(r.identitySecret))
	e.GET("/logout", r.h.Logout)
}
