package router

import (
	"github.com/Rizwank123/LahziCart/shared/identity"
	"github.com/Rizwank123/lahziCart/user-service/internal/handler"
	"github.com/labstack/echo/v4"
)

type UserRouter struct {
	h              *handler.UserController
	identitySecret string
}

func NewUserRouter(h *handler.UserController, identitySecrets ...string) *UserRouter {
	identitySecret := ""
	if len(identitySecrets) > 0 {
		identitySecret = identitySecrets[0]
	}
	return &UserRouter{h: h, identitySecret: identitySecret}
}

func (h *UserRouter) RegisterRoutes(e *echo.Echo) {
	verified := identity.VerificationMiddleware(h.identitySecret)
	e.GET("/users/:id", h.h.FindUserByID, verified)
	e.GET("/users/email", h.h.FindUserByEmail, verified)
	e.GET("/users/phone", h.h.FindUserByPhone, verified)
	e.PUT("/users/:id", h.h.UpdateUser, verified)
	e.DELETE("/users/:id", h.h.DeleteUser, verified)
}
