package repository

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/repository/sqlcgen"
)

type PostgresChaosRepository struct {
	pool *pgxpool.Pool
}

func NewPostgresChaosRepository(pool *pgxpool.Pool) *PostgresChaosRepository {
	return &PostgresChaosRepository{pool: pool}
}

func (r *PostgresChaosRepository) queries(ctx context.Context) *sqlcgen.Queries {
	return getQuerier(ctx, r.pool)
}

func (r *PostgresChaosRepository) ResetBattleTestProduct(ctx context.Context, sku string, targetQty int) (uuid.UUID, error) {
	q := r.queries(ctx)

	productID, err := q.LockProductIDBySKU(ctx, sku)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, domain.NewNotFoundError("product", sku)
		}
		return uuid.Nil, err
	}

	if err := q.DeleteSingleProductOutboundOrders(ctx, productID); err != nil {
		return uuid.Nil, err
	}

	if _, err := q.LockBattleTestBatches(ctx, productID); err != nil {
		return uuid.Nil, err
	}
	batchID, err := q.PickBattleTestBatch(ctx, productID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, domain.NewNotFoundError("inventory_batch", sku)
		}
		return uuid.Nil, err
	}

	if err := q.ResetBattleTestBatches(ctx, sqlcgen.ResetBattleTestBatchesParams{
		BattleBatchID: batchID,
		TargetQty:     int32(targetQty),
		ProductID:     productID,
	}); err != nil {
		return uuid.Nil, err
	}

	return productID, nil
}

func (r *PostgresChaosRepository) GetProductAvailableStock(ctx context.Context, productID uuid.UUID) (int, error) {
	avail, err := r.queries(ctx).GetProductAvailableStock(ctx, productID)
	if err != nil {
		return 0, err
	}
	return int(avail), nil
}
