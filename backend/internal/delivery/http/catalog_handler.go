package httpdelivery

import (
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
)

type CatalogHandler struct {
	uc     *usecase.CatalogUsecase
	logger *slog.Logger
}

func NewCatalogHandler(uc *usecase.CatalogUsecase, logger *slog.Logger) *CatalogHandler {
	return &CatalogHandler{uc: uc, logger: logger}
}

func (h *CatalogHandler) ListLocations(w http.ResponseWriter, r *http.Request) {
	var filter domain.LocationFilter

	if z := strings.TrimSpace(r.URL.Query().Get("zone")); z != "" {
		filter.Zone = &z
	}
	if rawType := strings.TrimSpace(r.URL.Query().Get("location_type")); rawType != "" {
		lt := domain.LocationType(rawType)
		if !lt.IsValid() {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid location_type filter", map[string]any{
				"fields": map[string]string{"location_type": "must be STORAGE or PACKING"},
			}))
			return
		}
		filter.LocationType = &lt
	}

	locations, err := h.uc.ListLocations(r.Context(), filter)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, locations)
}

func (h *CatalogHandler) GetLocationBatches(w http.ResponseWriter, r *http.Request) {
	rawID := chi.URLParam(r, "id")
	id, err := uuid.Parse(rawID)
	if err != nil {
		WriteError(w, r, h.logger, domain.NewValidationError("invalid location id", map[string]any{
			"fields": map[string]string{"id": "must be a valid UUID"},
		}))
		return
	}

	res, err := h.uc.GetLocationBatches(r.Context(), id)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, res)
}

func (h *CatalogHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	pag, err := parsePagination(r)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	var search *string
	if s := strings.TrimSpace(r.URL.Query().Get("search")); s != "" {
		if !utf8.ValidString(s) || strings.ContainsRune(s, 0) {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid search parameter", map[string]any{
				"fields": map[string]string{"search": "must be plain UTF-8 text"},
			}))
			return
		}
		search = &s
	}

	items, meta, err := h.uc.ListProducts(r.Context(), domain.ProductFilter{
		Search:     search,
		Pagination: pag,
	})
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WritePaginatedJSON(w, r, http.StatusOK, items, meta)
}

func (h *CatalogHandler) GetInventorySummary(w http.ResponseWriter, r *http.Request) {
	summary, err := h.uc.GetInventorySummary(r.Context())
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WriteJSON(w, r, http.StatusOK, summary)
}

func (h *CatalogHandler) ListLedger(w http.ResponseWriter, r *http.Request) {
	pag, err := parsePagination(r)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}

	filter := domain.LedgerFilter{Pagination: pag}

	if rawProd := strings.TrimSpace(r.URL.Query().Get("product_id")); rawProd != "" {
		id, err := uuid.Parse(rawProd)
		if err != nil {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid product_id", map[string]any{
				"fields": map[string]string{"product_id": "must be a valid UUID"},
			}))
			return
		}
		filter.ProductID = &id
	}

	if rawLoc := strings.TrimSpace(r.URL.Query().Get("location_id")); rawLoc != "" {
		id, err := uuid.Parse(rawLoc)
		if err != nil {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid location_id", map[string]any{
				"fields": map[string]string{"location_id": "must be a valid UUID"},
			}))
			return
		}
		filter.LocationID = &id
	}

	if rawMove := strings.TrimSpace(r.URL.Query().Get("movement_type")); rawMove != "" {
		mt := domain.MovementType(rawMove)
		if !mt.IsValid() {
			WriteError(w, r, h.logger, domain.NewValidationError("invalid movement_type", map[string]any{
				"fields": map[string]string{"movement_type": "must be a valid MovementType enum"},
			}))
			return
		}
		filter.MovementType = &mt
	}

	items, meta, err := h.uc.ListLedger(r.Context(), filter)
	if err != nil {
		WriteError(w, r, h.logger, err)
		return
	}
	WritePaginatedJSON(w, r, http.StatusOK, items, meta)
}

// keeps the row offset inside int32 even at the largest limit
const maxPage = 1_000_000

func parsePagination(r *http.Request) (domain.Pagination, error) {
	page := 1
	limit := 20

	if raw := strings.TrimSpace(r.URL.Query().Get("page")); raw != "" {
		p, err := strconv.Atoi(raw)
		if err != nil || p < 1 || p > maxPage {
			return domain.Pagination{}, domain.NewValidationError("invalid page parameter", map[string]any{
				"fields": map[string]string{"page": "must be an integer between 1 and 1000000"},
			})
		}
		page = p
	}

	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		l, err := strconv.Atoi(raw)
		if err != nil || l < 1 || l > 100 {
			return domain.Pagination{}, domain.NewValidationError("invalid limit parameter", map[string]any{
				"fields": map[string]string{"limit": "must be an integer between 1 and 100"},
			})
		}
		limit = l
	}

	return domain.Pagination{Page: page, Limit: limit}, nil
}
