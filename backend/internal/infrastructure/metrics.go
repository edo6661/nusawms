package infrastructure

import (
	"net/http"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type Metrics struct {
	registry            *prometheus.Registry
	allocationsTotal    prometheus.Counter
	dlqEventsTotal      prometheus.Counter
	cbTripsTotal        prometheus.Counter
}

func NewMetrics() *Metrics {
	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	allocationsTotal := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "nusawms_allocations_total",
		Help: "Total number of successful outbound FEFO allocations.",
	})
	dlqEventsTotal := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "nusawms_dlq_events_total",
		Help: "Total number of events persisted to the dead letter queue.",
	})
	cbTripsTotal := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "nusawms_circuit_breaker_trips_total",
		Help: "Total number of times the courier circuit breaker tripped to OPEN.",
	})

	reg.MustRegister(allocationsTotal, dlqEventsTotal, cbTripsTotal)

	return &Metrics{
		registry:         reg,
		allocationsTotal: allocationsTotal,
		dlqEventsTotal:   dlqEventsTotal,
		cbTripsTotal:     cbTripsTotal,
	}
}

func (m *Metrics) IncAllocation() {
	m.allocationsTotal.Inc()
}

func (m *Metrics) IncDLQEvent() {
	m.dlqEventsTotal.Inc()
}

func (m *Metrics) IncCircuitBreakerTrip() {
	m.cbTripsTotal.Inc()
}

func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}
