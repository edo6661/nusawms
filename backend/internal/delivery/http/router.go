package httpdelivery

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/nusawms/wms-backend/internal/domain"
)

type RouterDeps struct {
	Logger           *slog.Logger
	CORSOrigins      []string
	HealthHandler    *HealthHandler
	MetricsHandler   http.Handler
	CatalogHandler   *CatalogHandler
	InventoryHandler *InventoryHandler
	OutboundHandler  *OutboundHandler
	ChaosHandler     *ChaosHandler
}

func NewRouter(deps RouterDeps) http.Handler {
	r := chi.NewRouter()

	r.Use(TraceIDMiddleware)
	r.Use(RecovererMiddleware(deps.Logger))
	r.Use(CORSMiddleware(deps.CORSOrigins))
	r.Use(RequestLoggerMiddleware(deps.Logger))

	r.NotFound(func(w http.ResponseWriter, req *http.Request) {
		WriteError(w, req, deps.Logger, domain.NewNotFoundError("route", req.URL.Path))
	})

	r.Get("/healthz", deps.HealthHandler.Healthz)
	r.Get("/readyz", deps.HealthHandler.Readyz)
	if deps.MetricsHandler != nil {
		r.Handle("/metrics", deps.MetricsHandler)
	}

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Get("/locations", deps.CatalogHandler.ListLocations)
		v1.Get("/locations/{id}/batches", deps.CatalogHandler.GetLocationBatches)
		v1.Get("/products", deps.CatalogHandler.ListProducts)
		v1.Get("/inventory/summary", deps.CatalogHandler.GetInventorySummary)
		v1.Get("/ledger", deps.CatalogHandler.ListLedger)

		if deps.InventoryHandler != nil {
			v1.Post("/inventory/receive-putaway", deps.InventoryHandler.ReceivePutaway)
			v1.Patch("/inventory/batches/{id}/opname", deps.InventoryHandler.Opname)
			v1.Patch("/inventory/batches/{id}/status", deps.InventoryHandler.UpdateBatchStatus)
		}

		if deps.OutboundHandler != nil {
			v1.Post("/outbound/orders", deps.OutboundHandler.CreateOrder)
			v1.Get("/outbound/orders", deps.OutboundHandler.ListOrders)
			v1.Get("/outbound/orders/{id}", deps.OutboundHandler.GetOrder)
			v1.Post("/outbound/orders/{id}/pick", deps.OutboundHandler.PickOrder)
			v1.Post("/outbound/orders/{id}/dispatch", deps.OutboundHandler.DispatchOrder)
			v1.Post("/outbound/orders/{id}/cancel", deps.OutboundHandler.CancelOrder)
		}

		if deps.ChaosHandler != nil {
			v1.Get("/chaos/dlq", deps.ChaosHandler.ListDLQ)
			v1.Post("/chaos/dlq/poison-pill", deps.ChaosHandler.InjectPoisonPill)
			v1.Post("/chaos/dlq/{id}/replay", deps.ChaosHandler.ReplayDLQ)
			v1.Post("/chaos/battle-test", deps.ChaosHandler.RunBattleTest)
			v1.Get("/chaos/circuit-breaker", deps.ChaosHandler.GetCircuitBreaker)
			v1.Post("/chaos/circuit-breaker/mode", deps.ChaosHandler.SetCircuitBreakerMode)
			v1.Post("/chaos/circuit-breaker/probe", deps.ChaosHandler.ProbeCircuitBreaker)
		}
	})

	return r
}
