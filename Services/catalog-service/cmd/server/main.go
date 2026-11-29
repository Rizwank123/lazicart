package main

import (
	"context"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Rizwank123/LahziCart/catalog-service/internal/config"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/db"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/handler"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/repository"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/router"
	"github.com/Rizwank123/LahziCart/catalog-service/internal/service"
	sharedmw "github.com/Rizwank123/LahziCart/shared/middleware"
	"github.com/Rizwank123/LahziCart/shared/observability"
	objectstorage "github.com/Rizwank123/LahziCart/shared/storage"
	"github.com/labstack/echo/v4"
	"go.uber.org/zap"
)

func main() {
	logger, _ := zap.NewProduction()
	defer logger.Sync()

	cfg, err := config.LoadConfig()
	if err != nil {
		logger.Fatal("failed to load config", zap.Error(err))
	}
	shutdownTracer, err := observability.InitTracer(context.Background(), "catalog-service")
	if err != nil {
		logger.Fatal("failed to initialize tracing", zap.Error(err))
	}
	defer shutdownTracer(context.Background())

	pool, err := db.NewDatabase(cfg)
	if err != nil {
		logger.Fatal("failed to connect database", zap.Error(err))
	}
	defer pool.Close()

	objectStorageCtx, cancelObjectStorage := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancelObjectStorage()
	objectStore, err := objectstorage.NewMinIO(objectStorageCtx, objectstorage.Config{
		Endpoint:      cfg.MinIOEndpoint,
		AccessKey:     cfg.MinIOAccessKey,
		SecretKey:     cfg.MinIOSecretKey,
		Bucket:        cfg.MinIOBucket,
		PublicURL:     cfg.MinIOPublicURL,
		UseSSL:        cfg.MinIOUseSSL,
		PublicBucket:  cfg.MinIOPublicBucket,
		MaxUploadSize: cfg.MinIOMaxUploadSize,
		AutoProvision: cfg.MinIOAutoProvision,
	})
	if err != nil {
		logger.Fatal("failed to initialize object storage", zap.Error(err))
	}

	productRepo := repository.NewProductRepository(pool)
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()
	mediaCleanupService := service.NewMediaCleanupService(productRepo, objectStore, logger)
	go mediaCleanupService.Run(appCtx)

	productService := service.NewProductService(productRepo, logger, objectStore)
	productHandler := handler.NewProductHandler(productService, cfg.MinIOMaxUploadSize)
	productRouter := router.NewProductRouter(productHandler, cfg.IdentitySharedSecret)

	sellerRepo := repository.NewSellerRepository(pool)
	sellerService := service.NewSellerService(sellerRepo, productService)
	sellerHandler := handler.NewSellerHandler(sellerService)
	sellerRouter := router.NewSellerRouter(sellerHandler, cfg.IdentitySharedSecret)

	mediaRepo := repository.NewMediaRepository(pool)
	mediaService := service.NewMediaService(objectStore, mediaRepo, logger)
	mediaHandler := handler.NewMediaHandler(mediaService, cfg.MinIOMaxUploadSize)
	mediaRouter := router.NewMediaRouter(mediaHandler, cfg.IdentitySharedSecret)

	e := echo.New()
	e.Use(observability.TracingMiddleware("catalog-service"))
	e.Validator = sharedmw.NewValidator()
	e.Use(sharedmw.NewRecoveryMiddleware(logger).Recover)
	e.Use(sharedmw.NewRequestIDMiddleware("X-Request-ID").Inject)
	e.Use(sharedmw.NewLoggingMiddleware(logger, "/health").Log)
	e.Use(sharedmw.NewMetricsMiddleware("catalog-service").Collect)
	e.Use(sharedmw.NewCORSMiddleware(sharedmw.DefaultCORSConfig()))

	productRouter.RegisterRoutes(e)
	sellerRouter.RegisterRoutes(e)
	mediaRouter.RegisterRoutes(e)
	e.GET("/health", func(c echo.Context) error {
		return c.String(http.StatusOK, "OK")
	})

	go func() {
		logger.Info("catalog-service started", zap.String("port", cfg.AppPort))
		if err := e.Start(":" + cfg.AppPort); err != nil && err != http.ErrServerClosed {
			logger.Fatal("server error", zap.Error(err))
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	cancelApp()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := e.Shutdown(ctx); err != nil {
		logger.Error("shutdown error", zap.Error(err))
	}
}
