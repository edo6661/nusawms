package infrastructure

import (
	"context"
	"net"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	amqp "github.com/rabbitmq/amqp091-go"
)

type HealthReadinessChecker struct {
	pool        *pgxpool.Pool
	rabbitMQURL string
}

func NewHealthReadinessChecker(pool *pgxpool.Pool, rabbitMQURL string) *HealthReadinessChecker {
	return &HealthReadinessChecker{
		pool:        pool,
		rabbitMQURL: rabbitMQURL,
	}
}

func (c *HealthReadinessChecker) CheckPostgres(ctx context.Context) error {
	return c.pool.Ping(ctx)
}

func (c *HealthReadinessChecker) CheckRabbitMQ(ctx context.Context) error {
	dialer := &net.Dialer{Timeout: 2 * time.Second}
	conn, err := amqp.DialConfig(c.rabbitMQURL, amqp.Config{
		Dial: func(network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, network, addr)
		},
	})
	if err != nil {
		return err
	}
	return conn.Close()
}
