package usecase

import (
	"context"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
)

type CatalogUsecase struct {
	repo domain.CatalogRepository
}

func NewCatalogUsecase(repo domain.CatalogRepository) *CatalogUsecase {
	return &CatalogUsecase{repo: repo}
}

func (u *CatalogUsecase) ListLocations(ctx context.Context, filter domain.LocationFilter) ([]domain.LocationRackSummary, error) {
	return u.repo.ListLocations(ctx, filter)
}

func (u *CatalogUsecase) GetLocationBatches(ctx context.Context, locationID uuid.UUID) (*domain.LocationBatches, error) {
	loc, err := u.repo.GetLocationByID(ctx, locationID)
	if err != nil {
		return nil, err
	}
	batches, err := u.repo.ListBatchesByLocationID(ctx, locationID)
	if err != nil {
		return nil, err
	}
	return &domain.LocationBatches{
		Location: *loc,
		Batches:  batches,
	}, nil
}

func (u *CatalogUsecase) ListProducts(ctx context.Context, filter domain.ProductFilter) ([]domain.ProductSummary, domain.PageMeta, error) {
	items, total, err := u.repo.ListProducts(ctx, filter)
	if err != nil {
		return nil, domain.PageMeta{}, err
	}
	return items, domain.PageMeta{
		Page:  filter.Pagination.Page,
		Limit: filter.Pagination.Limit,
		Total: total,
	}, nil
}

func (u *CatalogUsecase) GetInventorySummary(ctx context.Context) (*domain.InventorySummary, error) {
	return u.repo.GetInventorySummary(ctx)
}

func (u *CatalogUsecase) ListLedger(ctx context.Context, filter domain.LedgerFilter) ([]domain.StockLedgerEntry, domain.PageMeta, error) {
	items, total, err := u.repo.ListLedger(ctx, filter)
	if err != nil {
		return nil, domain.PageMeta{}, err
	}
	return items, domain.PageMeta{
		Page:  filter.Pagination.Page,
		Limit: filter.Pagination.Limit,
		Total: total,
	}, nil
}
