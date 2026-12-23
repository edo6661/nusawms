package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/nusawms/wms-backend/internal/domain"
	"github.com/nusawms/wms-backend/internal/usecase"
	amqp "github.com/rabbitmq/amqp091-go"
)

const (
	ExchangeEvents          = "wms.events"
	QueueOutboundDispatched = "wms.outbound.dispatched"
	ExchangeDLX             = "wms.dlx"
	QueueDLQ                = "wms.dlq"
	RoutingKeyDLQ           = "wms.dlq"
)

type RabbitMQClient struct {
	conn      *amqp.Connection
	pubCh     *amqp.Channel
	confirmCh <-chan amqp.Confirmation
	pubMu     sync.Mutex
	errStore  sync.Map
	logger    *slog.Logger
}

func NewRabbitMQClient(url string, logger *slog.Logger) (*RabbitMQClient, error) {
	conn, err := amqp.Dial(url)
	if err != nil {
		return nil, fmt.Errorf("dial rabbitmq: %w", err)
	}

	pubCh, err := conn.Channel()
	if err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("open rabbitmq publish channel: %w", err)
	}

	if err := declareTopology(pubCh); err != nil {
		_ = pubCh.Close()
		_ = conn.Close()
		return nil, err
	}

	if err := pubCh.Confirm(false); err != nil {
		_ = pubCh.Close()
		_ = conn.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}

	confirmCh := pubCh.NotifyPublish(make(chan amqp.Confirmation, 64))

	return &RabbitMQClient{
		conn:      conn,
		pubCh:     pubCh,
		confirmCh: confirmCh,
		logger:    logger,
	}, nil
}

func declareTopology(ch *amqp.Channel) error {
	if err := ch.ExchangeDeclare(ExchangeEvents, "topic", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %s: %w", ExchangeEvents, err)
	}
	if err := ch.ExchangeDeclare(ExchangeDLX, "direct", true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare exchange %s: %w", ExchangeDLX, err)
	}

	if _, err := ch.QueueDeclare(QueueDLQ, true, false, false, false, nil); err != nil {
		return fmt.Errorf("declare queue %s: %w", QueueDLQ, err)
	}
	if err := ch.QueueBind(QueueDLQ, RoutingKeyDLQ, ExchangeDLX, false, nil); err != nil {
		return fmt.Errorf("bind queue %s: %w", QueueDLQ, err)
	}

	mainArgs := amqp.Table{
		"x-dead-letter-exchange":    ExchangeDLX,
		"x-dead-letter-routing-key": RoutingKeyDLQ,
	}
	if _, err := ch.QueueDeclare(QueueOutboundDispatched, true, false, false, false, mainArgs); err != nil {
		return fmt.Errorf("declare queue %s: %w", QueueOutboundDispatched, err)
	}

	for _, rk := range []string{string(domain.OutboxEventTypeOutboundDispatched), string(domain.OutboxEventTypeChaosPoisonPill)} {
		if err := ch.QueueBind(QueueOutboundDispatched, rk, ExchangeEvents, false, nil); err != nil {
			return fmt.Errorf("bind queue %s (%s): %w", QueueOutboundDispatched, rk, err)
		}
	}

	return nil
}

func (c *RabbitMQClient) Publish(ctx context.Context, event domain.OutboxEvent, traceID string) error {
	c.pubMu.Lock()
	defer c.pubMu.Unlock()

	headers := amqp.Table{}
	if traceID != "" {
		headers["trace_id"] = traceID
	}

	err := c.pubCh.PublishWithContext(
		ctx,
		ExchangeEvents,
		string(event.EventType),
		false,
		false,
		amqp.Publishing{
			DeliveryMode: amqp.Persistent,
			ContentType:  "application/json",
			MessageId:    event.ID.String(),
			Timestamp:    time.Now(),
			Headers:      headers,
			Body:         event.Payload,
		},
	)
	if err != nil {
		return fmt.Errorf("publish event %s: %w", event.ID, err)
	}

	select {
	case conf, ok := <-c.confirmCh:
		if !ok {
			return errors.New("rabbitmq publish confirm channel closed")
		}
		if !conf.Ack {
			return fmt.Errorf("rabbitmq nacked publish for event %s", event.ID)
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *RabbitMQClient) Close() error {
	var errs []error
	if c.pubCh != nil {
		if err := c.pubCh.Close(); err != nil && !errors.Is(err, amqp.ErrClosed) {
			errs = append(errs, err)
		}
	}
	if c.conn != nil {
		if err := c.conn.Close(); err != nil && !errors.Is(err, amqp.ErrClosed) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

func (c *RabbitMQClient) RunOutboxPoller(
	ctx context.Context,
	uc *usecase.EventUsecase,
	interval time.Duration,
	batchSize int,
	maxRetries int,
) {
	if interval <= 0 {
		interval = 500 * time.Millisecond
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		if _, err := uc.ProcessOutboxBatch(ctx, batchSize, maxRetries); err != nil && !errors.Is(err, context.Canceled) {
			if c.logger != nil {
				c.logger.Error("outbox poller iteration failed", slog.Any("error", err))
			}
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (c *RabbitMQClient) RunInboxConsumer(
	ctx context.Context,
	uc *usecase.EventUsecase,
	maxRetries int,
	baseBackoff time.Duration,
) error {
	if maxRetries <= 0 {
		maxRetries = 3
	}
	if baseBackoff <= 0 {
		baseBackoff = 100 * time.Millisecond
	}

	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("open inbox consumer channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(10, 0, false); err != nil {
		return fmt.Errorf("set inbox qos: %w", err)
	}

	deliveries, err := ch.Consume(QueueOutboundDispatched, "nusawms-inbox-consumer", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", QueueOutboundDispatched, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-deliveries:
			if !ok {
				return nil
			}
			c.processInboxDelivery(ctx, uc, msg, maxRetries, baseBackoff)
		}
	}
}

func (c *RabbitMQClient) processInboxDelivery(
	ctx context.Context,
	uc *usecase.EventUsecase,
	msg amqp.Delivery,
	maxRetries int,
	baseBackoff time.Duration,
) {
	eventID := parseEventID(msg.MessageId)
	traceID := extractHeaderString(msg.Headers, "trace_id")
	msgCtx := domain.WithTraceID(ctx, traceID)

	var lastErr error
	for attempt := 0; attempt < maxRetries; attempt++ {
		if err := uc.HandleInboxMessage(msgCtx, eventID, msg.RoutingKey, json.RawMessage(msg.Body)); err == nil {
			if ackErr := msg.Ack(false); ackErr != nil && c.logger != nil {
				c.logger.Warn("inbox ack failed", slog.String("event_id", eventID.String()), slog.Any("error", ackErr))
			}
			return
		} else {
			lastErr = err
		}

		if attempt < maxRetries-1 {
			delay := backoffWithJitter(baseBackoff, attempt)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				_ = msg.Nack(false, true)
				return
			case <-timer.C:
			}
		}
	}

	if lastErr != nil {
		c.errStore.Store(eventID.String(), lastErr.Error())
		if c.logger != nil {
			c.logger.Warn("inbox message exhausted retries, dead-lettering",
				slog.String("event_id", eventID.String()),
				slog.String("routing_key", msg.RoutingKey),
				slog.String("trace_id", traceID),
				slog.Any("error", lastErr),
			)
		}
	}
	if nackErr := msg.Nack(false, false); nackErr != nil && c.logger != nil {
		c.logger.Warn("inbox nack failed", slog.String("event_id", eventID.String()), slog.Any("error", nackErr))
	}
}

func (c *RabbitMQClient) RunDLQConsumer(ctx context.Context, uc *usecase.EventUsecase) error {
	ch, err := c.conn.Channel()
	if err != nil {
		return fmt.Errorf("open dlq consumer channel: %w", err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(10, 0, false); err != nil {
		return fmt.Errorf("set dlq qos: %w", err)
	}

	deliveries, err := ch.Consume(QueueDLQ, "nusawms-dlq-consumer", false, false, false, false, nil)
	if err != nil {
		return fmt.Errorf("consume %s: %w", QueueDLQ, err)
	}

	for {
		select {
		case <-ctx.Done():
			return nil
		case msg, ok := <-deliveries:
			if !ok {
				return nil
			}
			origID := parseEventID(msg.MessageId)
			routingKey := extractOriginalRoutingKey(msg)
			reason := "routed to wms.dlq after consumer rejection"
			if v, loaded := c.errStore.LoadAndDelete(origID.String()); loaded {
				if s, ok := v.(string); ok && s != "" {
					reason = s
				}
			}

			if _, err := uc.HandleDLQMessage(ctx, origID, routingKey, json.RawMessage(msg.Body), reason); err != nil {
				if c.logger != nil {
					c.logger.Error("persist dlq message failed", slog.String("event_id", origID.String()), slog.Any("error", err))
				}
				_ = msg.Nack(false, true)
				continue
			}
			_ = msg.Ack(false)
		}
	}
}

func backoffWithJitter(base time.Duration, attempt int) time.Duration {
	mult := 1 << attempt
	delay := base * time.Duration(mult)
	jitter := time.Duration(rand.Int64N(int64(base/2) + 1))
	return delay + jitter
}

func parseEventID(raw string) uuid.UUID {
	if id, err := uuid.Parse(raw); err == nil {
		return id
	}
	return uuid.New()
}

func extractHeaderString(headers amqp.Table, key string) string {
	if headers == nil {
		return ""
	}
	if v, ok := headers[key].(string); ok {
		return v
	}
	return ""
}

func extractOriginalRoutingKey(msg amqp.Delivery) string {
	if msg.Headers != nil {
		if xDeath, ok := msg.Headers["x-death"].([]any); ok && len(xDeath) > 0 {
			if entry, ok := xDeath[0].(amqp.Table); ok {
				if rks, ok := entry["routing-keys"].([]any); ok && len(rks) > 0 {
					if rk, ok := rks[0].(string); ok && rk != "" {
						return rk
					}
				}
			}
		}
	}
	return msg.RoutingKey
}
