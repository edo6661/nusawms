package httpdelivery

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/nusawms/wms-backend/internal/domain"
)

type RouterDeps struct {
	Logger         *slog.Logger
	CORSOrigins    []string
	HealthHandler  *HealthHandler
	CatalogHandler *CatalogHandler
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

	r.Route("/api/v1", func(v1 chi.Router) {
		v1.Get("/locations", deps.CatalogHandler.ListLocations)
		v1.Get("/locations/{id}/batches", deps.CatalogHandler.GetLocationBatches)
		v1.Get("/products", deps.CatalogHandler.ListProducts)
		v1.Get("/inventory/summary", deps.CatalogHandler.GetInventorySummary)
		v1.Get("/ledger", deps.CatalogHandler.ListLedger)
	})

	return r
}
