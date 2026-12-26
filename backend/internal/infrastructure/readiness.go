package infrastructure

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
)

type HealthReadinessChecker struct {
	pool   *pgxpool.Pool
	broker *RabbitMQClient
}

func NewHealthReadinessChecker(pool *pgxpool.Pool, broker *RabbitMQClient) *HealthReadinessChecker {
	return &HealthReadinessChecker{pool: pool, broker: broker}
}

func (c *HealthReadinessChecker) CheckPostgres(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

func (c *HealthReadinessChecker) CheckRabbitMQ(_ context.Context) error {
	return c.broker.Healthy()
}
