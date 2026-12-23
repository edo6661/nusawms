package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	httpdelivery "github.com/nusawms/wms-backend/internal/delivery/http"
	"github.com/nusawms/wms-backend/internal/infrastructure"
	"github.com/nusawms/wms-backend/internal/repository"
	"github.com/nusawms/wms-backend/internal/usecase"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintf(os.Stderr, "fatal: %v\n", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := infrastructure.LoadConfig()
	if err != nil {
		return err
	}

	logger := infrastructure.NewLogger(cfg.LogLevel)
	ctx := context.Background()

	pool, err := infrastructure.NewPostgresPool(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	readinessChecker := infrastructure.NewHealthReadinessChecker(pool, cfg.RabbitMQURL)
	txMgr := repository.NewPostgresTxManager(pool)
	catalogRepo := repository.NewPostgresCatalogRepository(pool)
	catalogUC := usecase.NewCatalogUsecase(catalogRepo)
	inventoryRepo := repository.NewPostgresInventoryRepository(pool)
	inventoryUC := usecase.NewInventoryUsecase(txMgr, inventoryRepo)
	courierClient := infrastructure.NewMockCourierClient()
	outboundRepo := repository.NewPostgresOutboundRepository(pool)
	outboundUC := usecase.NewOutboundUsecase(txMgr, outboundRepo, courierClient)

	router := httpdelivery.NewRouter(httpdelivery.RouterDeps{
		Logger:           logger,
		CORSOrigins:      cfg.CORSOrigins,
		HealthHandler:    httpdelivery.NewHealthHandler(readinessChecker),
		CatalogHandler:   httpdelivery.NewCatalogHandler(catalogUC, logger),
		InventoryHandler: httpdelivery.NewInventoryHandler(inventoryUC, logger),
		OutboundHandler:  httpdelivery.NewOutboundHandler(outboundUC, logger),
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      router,
		ReadTimeout:  cfg.ReadTimeout,
		WriteTimeout: cfg.WriteTimeout,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("nusawms api server listening",
			slog.String("addr", srv.Addr),
			slog.String("env", cfg.AppEnv),
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case sig := <-sigCh:
		logger.Info("shutdown signal received", slog.String("signal", sig.String()))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	logger.Info("nusawms api server stopped cleanly")
	return nil
}
