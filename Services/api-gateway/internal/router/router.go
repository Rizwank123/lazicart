package router

import (
	"github.com/labstack/echo/v4"
	echoSwagger "github.com/swaggo/echo-swagger"
	"go.uber.org/zap"

	"github.com/Rizwank123/LahziCart/api-gateway/internal/config"
	"github.com/Rizwank123/LahziCart/api-gateway/internal/middleware"
	"github.com/Rizwank123/LahziCart/api-gateway/internal/proxy"
)

func Register(e *echo.Echo, cfg *config.ApiGateWayConfig, sessions middleware.SessionStore, logger *zap.Logger) {

	e.GET("/swagger/*", echoSwagger.WrapHandler)

	e.GET("/health", func(c echo.Context) error {
		return c.String(200, "OK")
	})

	authProxy := proxy.NewProxy(cfg.AuthServiceURL, "/api/auth", "")
	userProxy := proxy.NewProxy(cfg.UserServiceURL, "/api/users", "/users")
	productProxy := proxy.NewProxy(cfg.ProductServiceURL, "/api/products", "/products")
	sellerProxy := proxy.NewProxy(cfg.ProductServiceURL, "/api/seller", "/seller")
	mediaProxy := proxy.NewProxy(cfg.ProductServiceURL, "/api/media", "/media")
	inventoryProxy := proxy.NewProxy(cfg.InventoryServiceURL, "/api/inventory", "/inventory")
	cartProxy := proxy.NewProxy(cfg.CartServiceURL, "/api/carts", "/carts")
	orderProxy := proxy.NewProxy(cfg.OrderServiceURL, "/api/orders", "/orders")
	paymentProxy := proxy.NewProxy(cfg.PaymentServiceURL, "/api/payments", "/payments")
	notificationProxy := proxy.NewProxy(cfg.NotificationServiceURL, "/api/notifications", "/notifications")
	deliveryProxy := proxy.NewProxy(cfg.DeliveryServiceURL, "/api/deliveries", "/deliveries")

	e.GET("/api/products", productProxy)
	e.GET("/api/products/*", productProxy)

	// Every protected route first verifies the token, then checks that the
	// session is still live, then resolves and signs the caller identity.
	identitySecret := cfg.IdentitySharedSecret
	if identitySecret == "" {
		identitySecret = cfg.JWTSecret
	}
	protected := func(group *echo.Group) *echo.Group {
		group.Use(middleware.JWTMiddleware(cfg.JWTSecret))
		group.Use(middleware.RevocationMiddleware(sessions, logger))
		group.Use(middleware.IdentityMiddlewareWithSecret(identitySecret))
		return group
	}

	// Role elevation is an authenticated account operation. The static route
	// is registered before the public auth wildcard so Echo selects this
	// protected route instead of the wildcard handler.
	authGroup := protected(e.Group("/api/auth"))
	authGroup.POST("/upgrade-role", authProxy)
	e.Any("/api/auth/*", authProxy)

	userGroup := protected(e.Group("/api/users"))
	userGroup.Any("/*", userProxy)

	productGroup := protected(e.Group("/api/products"))
	productGroup.POST("", productProxy, middleware.RequireRole("admin"))
	productGroup.POST("/reviews", productProxy)
	productGroup.POST("/images", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.POST("/:id/images", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.PUT("/:id", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.PUT("/reviews/:id", productProxy)
	productGroup.PUT("/images/:id", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.PUT("/images/:id/upload", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.DELETE("/:id", productProxy, middleware.RequireRole("seller", "admin"))
	productGroup.DELETE("/reviews/:id", productProxy)
	productGroup.DELETE("/images/:id", productProxy, middleware.RequireRole("seller", "admin"))

	sellerGroup := protected(e.Group("/api/seller"))
	sellerGroup.Use(middleware.RequireRole("seller", "admin"))
	sellerGroup.GET("/profile", sellerProxy)
	sellerGroup.POST("/profile", sellerProxy)
	sellerGroup.GET("/products", sellerProxy)
	sellerGroup.POST("/products", sellerProxy)
	sellerGroup.PATCH("/products/*/status", sellerProxy)
	sellerGroup.GET("/offers", sellerProxy)
	sellerGroup.POST("/offers", sellerProxy)
	sellerGroup.PATCH("/offers/*/status", sellerProxy)
	sellerGroup.DELETE("/offers/*", sellerProxy)

	mediaGroup := protected(e.Group("/api/media"))
	mediaGroup.POST("/images", mediaProxy)
	mediaGroup.DELETE("/images", mediaProxy)

	inventoryGroup := protected(e.Group("/api/inventory"))
	inventoryGroup.Any("", inventoryProxy)
	inventoryGroup.Any("/*", inventoryProxy)

	cartGroup := protected(e.Group("/api/carts"))
	cartGroup.Any("", cartProxy)
	cartGroup.Any("/*", cartProxy)

	orderGroup := protected(e.Group("/api/orders"))
	orderGroup.Any("", orderProxy)
	orderGroup.Any("/*", orderProxy)

	// Razorpay webhook (no JWT: calls come from Razorpay servers).
	e.POST("/api/payments/webhooks/razorpay", paymentProxy)

	paymentGroup := protected(e.Group("/api/payments"))
	paymentGroup.Any("", paymentProxy)
	paymentGroup.Any("/*", paymentProxy)

	notificationGroup := protected(e.Group("/api/notifications"))
	notificationGroup.Any("", notificationProxy)
	notificationGroup.Any("/*", notificationProxy)

	deliveryGroup := protected(e.Group("/api/deliveries"))
	deliveryGroup.Any("", deliveryProxy)
	deliveryGroup.Any("/*", deliveryProxy)
}
