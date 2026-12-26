package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"net"
	"sync"
	"sync/atomic"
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

const (
	brokerDialTimeout    = 5 * time.Second
	brokerPublishTimeout = 5 * time.Second
	brokerCloseTimeout   = 2 * time.Second
	reconnectMinDelay    = 500 * time.Millisecond
	reconnectMaxDelay    = 10 * time.Second
	outboxOutagePause    = 3 * time.Second
	expectedConsumers    = 2
)

var errClientClosed = errors.New("rabbitmq client is closed")

type RabbitMQClient struct {
	url       string
	connMu    sync.Mutex
	conn      *amqp.Connection
	socket    net.Conn
	live      atomic.Pointer[amqp.Connection]
	pubCh     *amqp.Channel
	closed    bool
	pubMu     sync.Mutex
	consumers atomic.Int32
	errStore  sync.Map
	logger    *slog.Logger
}

func NewRabbitMQClient(url string, logger *slog.Logger) (*RabbitMQClient, error) {
	c := &RabbitMQClient{url: url, logger: logger}
	if _, _, err := c.session(); err != nil {
		return nil, err
	}
	return c, nil
}

// session returns a live connection and publish channel, dialing again after the broker dropped them
func (c *RabbitMQClient) session() (*amqp.Connection, *amqp.Channel, error) {
	c.connMu.Lock()
	defer c.connMu.Unlock()

	if c.closed {
		return nil, nil, errClientClosed
	}

	if c.conn == nil || c.conn.IsClosed() {
		var socket net.Conn
		conn, err := amqp.DialConfig(c.url, amqp.Config{Dial: func(network, addr string) (net.Conn, error) {
			s, dialErr := amqp.DefaultDial(brokerDialTimeout)(network, addr)
			socket = s
			return s, dialErr
		}})
		if err != nil {
			return nil, nil, fmt.Errorf("dial rabbitmq: %w", err)
		}
		c.conn = conn
		c.socket = socket
		c.live.Store(conn)
		c.pubCh = nil
	}

	if c.pubCh == nil || c.pubCh.IsClosed() {
		ch, err := openPublishChannel(c.conn, c.socket)
		if err != nil {
			return nil, nil, err
		}
		c.pubCh = ch
	}

	return c.conn, c.pubCh, nil
}

// openPublishChannel is bounded because a broker under a resource alarm stops reading and never answers.
// the socket is closed directly, a protocol level close would wait for that same silent broker
func openPublishChannel(conn *amqp.Connection, socket net.Conn) (*amqp.Channel, error) {
	stuck := time.AfterFunc(brokerDialTimeout, func() { _ = socket.Close() })
	defer stuck.Stop()
	return declarePublishChannel(conn)
}

func declarePublishChannel(conn *amqp.Connection) (*amqp.Channel, error) {
	ch, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("open rabbitmq publish channel: %w", err)
	}
	if err := declareTopology(ch); err != nil {
		_ = ch.Close()
		return nil, err
	}
	if err := ch.Confirm(false); err != nil {
		_ = ch.Close()
		return nil, fmt.Errorf("enable publisher confirms: %w", err)
	}
	return ch, nil
}

// Healthy reports the state of the connection the workers really use, not whether a new one could be opened
func (c *RabbitMQClient) Healthy() error {
	// read without connMu, a redial in progress must not stall the readiness probe
	if conn := c.live.Load(); conn == nil || conn.IsClosed() {
		return errors.New("rabbitmq connection is down")
	}
	if active := c.consumers.Load(); active < expectedConsumers {
		return fmt.Errorf("%d of %d rabbitmq consumers running", active, expectedConsumers)
	}
	return nil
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

	_, ch, err := c.session()
	if err != nil {
		return fmt.Errorf("%w: %w", domain.ErrBrokerUnavailable, err)
	}

	headers := amqp.Table{}
	if traceID != "" {
		headers["trace_id"] = traceID
	}

	// the relay holds outbox row locks while publishing, so a silent broker must not keep them forever
	pubCtx, cancel := context.WithTimeout(ctx, brokerPublishTimeout)
	defer cancel()

	confirm, err := ch.PublishWithDeferredConfirmWithContext(
		pubCtx,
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
		return fmt.Errorf("%w: publish event %s: %w", domain.ErrBrokerUnavailable, event.ID, err)
	}

	acked, err := confirm.WaitContext(pubCtx)
	if err != nil {
		c.dropPublishChannel(ch)
		return fmt.Errorf("%w: confirm event %s: %w", domain.ErrBrokerUnavailable, event.ID, err)
	}
	if !acked {
		// a closing channel resolves pending confirms as not acked, which is an outage and not a rejection
		if ch.IsClosed() {
			return fmt.Errorf("%w: channel closed before event %s was confirmed", domain.ErrBrokerUnavailable, event.ID)
		}
		return fmt.Errorf("rabbitmq nacked publish for event %s", event.ID)
	}
	return nil
}

// dropPublishChannel forgets a stuck channel at once, its close handshake may wait for a silent broker
func (c *RabbitMQClient) dropPublishChannel(ch *amqp.Channel) {
	c.connMu.Lock()
	if c.pubCh == ch {
		c.pubCh = nil
	}
	c.connMu.Unlock()
	go func() { _ = ch.Close() }()
}

func (c *RabbitMQClient) Close() error {
	c.connMu.Lock()
	defer c.connMu.Unlock()

	c.closed = true
	if c.conn == nil || c.conn.IsClosed() {
		return nil
	}
	stuck := time.AfterFunc(brokerCloseTimeout, func() { _ = c.socket.Close() })
	defer stuck.Stop()
	if err := c.conn.Close(); err != nil && !errors.Is(err, amqp.ErrClosed) {
		return err
	}
	return nil
}

// consumeForever keeps one consumer alive across broker restarts until ctx is cancelled
func (c *RabbitMQClient) consumeForever(ctx context.Context, queue, tag string, handle func(amqp.Delivery)) error {
	delay := reconnectMinDelay
	for {
		started, err := c.consumeOnce(ctx, queue, tag, handle)
		if ctx.Err() != nil || errors.Is(err, errClientClosed) {
			return nil
		}
		if started {
			delay = reconnectMinDelay
		}
		if c.logger != nil {
			c.logger.Warn("rabbitmq consumer interrupted, reconnecting",
				slog.String("queue", queue),
				slog.Duration("retry_in", delay),
				slog.Any("error", err),
			)
		}

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
		delay = min(delay*2, reconnectMaxDelay)
	}
}

func (c *RabbitMQClient) consumeOnce(ctx context.Context, queue, tag string, handle func(amqp.Delivery)) (bool, error) {
	conn, _, err := c.session()
	if err != nil {
		return false, err
	}
	ch, err := conn.Channel()
	if err != nil {
		return false, fmt.Errorf("open consumer channel for %s: %w", queue, err)
	}
	defer func() { _ = ch.Close() }()

	if err := ch.Qos(10, 0, false); err != nil {
		return false, fmt.Errorf("set qos for %s: %w", queue, err)
	}
	deliveries, err := ch.Consume(queue, tag, false, false, false, false, nil)
	if err != nil {
		return false, fmt.Errorf("consume %s: %w", queue, err)
	}

	c.consumers.Add(1)
	defer c.consumers.Add(-1)

	for {
		select {
		case <-ctx.Done():
			return true, nil
		case msg, ok := <-deliveries:
			if !ok {
				return true, errors.New("delivery channel closed by broker")
			}
			handle(msg)
		}
	}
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
			if errors.Is(err, domain.ErrBrokerUnavailable) {
				select {
				case <-ctx.Done():
					return
				case <-time.After(outboxOutagePause):
				}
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

	return c.consumeForever(ctx, QueueOutboundDispatched, "nusawms-inbox-consumer", func(msg amqp.Delivery) {
		c.processInboxDelivery(ctx, uc, msg, maxRetries, baseBackoff)
	})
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
	return c.consumeForever(ctx, QueueDLQ, "nusawms-dlq-consumer", func(msg amqp.Delivery) {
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
			return
		}
		_ = msg.Ack(false)
	})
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
