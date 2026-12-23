package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	httpdelivery "github.com/nusawms/wms-backend/internal/delivery/http"
	"github.com/nusawms/wms-backend/internal/domain"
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

	rmqClient, err := infrastructure.NewRabbitMQClient(cfg.RabbitMQURL, logger)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := rmqClient.Close(); closeErr != nil {
			logger.Warn("rabbitmq close error", slog.Any("error", closeErr))
		}
	}()

	metrics := infrastructure.NewMetrics()
	readinessChecker := infrastructure.NewHealthReadinessChecker(pool, cfg.RabbitMQURL)
	txMgr := repository.NewPostgresTxManager(pool)
	catalogRepo := repository.NewPostgresCatalogRepository(pool)
	catalogUC := usecase.NewCatalogUsecase(catalogRepo)
	inventoryRepo := repository.NewPostgresInventoryRepository(pool)
	inventoryUC := usecase.NewInventoryUsecase(txMgr, inventoryRepo)
	courierClient := infrastructure.NewMockCourierClient(metrics)
	outboundRepo := repository.NewPostgresOutboundRepository(pool)
	outboundUC := usecase.NewOutboundUsecase(txMgr, outboundRepo, courierClient, metrics)
	eventRepo := repository.NewPostgresEventRepository(pool)
	eventsUC := usecase.NewEventUsecase(txMgr, eventRepo, rmqClient, logger, metrics)
	cooldownGuard := infrastructure.NewInMemoryCooldownGuard(domain.ChaosCooldownSeconds * time.Second)
	chaosRepo := repository.NewPostgresChaosRepository(pool)
	chaosUC := usecase.NewChaosUsecase(txMgr, chaosRepo, outboundUC, eventsUC, courierClient, cooldownGuard)

	workerCtx, cancelWorkers := context.WithCancel(context.Background())
	var wg sync.WaitGroup

	wg.Add(1)
	go func() {
		defer wg.Done()
		rmqClient.RunOutboxPoller(workerCtx, eventsUC, 500*time.Millisecond, 20, 5)
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := rmqClient.RunInboxConsumer(workerCtx, eventsUC, 3, 100*time.Millisecond); err != nil {
			logger.Error("inbox consumer stopped with error", slog.Any("error", err))
		}
	}()

	wg.Add(1)
	go func() {
		defer wg.Done()
		if err := rmqClient.RunDLQConsumer(workerCtx, eventsUC); err != nil {
			logger.Error("dlq consumer stopped with error", slog.Any("error", err))
		}
	}()

	router := httpdelivery.NewRouter(httpdelivery.RouterDeps{
		Logger:           logger,
		CORSOrigins:      cfg.CORSOrigins,
		HealthHandler:    httpdelivery.NewHealthHandler(readinessChecker),
		MetricsHandler:   metrics.Handler(),
		CatalogHandler:   httpdelivery.NewCatalogHandler(catalogUC, logger),
		InventoryHandler: httpdelivery.NewInventoryHandler(inventoryUC, logger),
		OutboundHandler:  httpdelivery.NewOutboundHandler(outboundUC, logger),
		ChaosHandler:     httpdelivery.NewChaosHandler(eventsUC, logger, chaosUC),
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
		cancelWorkers()
		wg.Wait()
		return err
	case sig := <-sigCh:
		logger.Info("shutdown signal received", slog.String("signal", sig.String()))
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		cancelWorkers()
		wg.Wait()
		return fmt.Errorf("graceful shutdown: %w", err)
	}

	cancelWorkers()
	wg.Wait()
	logger.Info("nusawms api server and workers stopped cleanly")
	return nil
}
