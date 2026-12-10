package observability

import "github.com/prometheus/client_golang/prometheus"

type Metrics struct {
	Registry     *prometheus.Registry
	HTTPRequests *prometheus.CounterVec
	HTTPDuration *prometheus.HistogramVec
	Ingested     prometheus.Counter
	Anomalies    prometheus.Counter
	AnomalyRate  prometheus.Gauge
	CacheHits    prometheus.Counter
	CacheMisses  prometheus.Counter
	CacheErrors  prometheus.Counter
}

func New() *Metrics {
	registry := prometheus.NewRegistry()
	m := &Metrics{
		Registry: registry,
		HTTPRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "http_requests_total", Help: "Total HTTP requests handled by the service.",
		}, []string{"method", "path", "status"}),
		HTTPDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name: "http_request_duration_seconds", Help: "HTTP request latency in seconds.",
			Buckets: prometheus.DefBuckets,
		}, []string{"method", "path"}),
		Ingested: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "ingested_events_total", Help: "Total metric events accepted for processing.",
		}),
		Anomalies: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "anomalies_total", Help: "Total events classified as anomalies.",
		}),
		AnomalyRate: prometheus.NewGauge(prometheus.GaugeOpts{
			Name: "anomaly_rate", Help: "Cumulative fraction of processed events classified as anomalies.",
		}),
		CacheHits: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "cache_hits_total", Help: "Number of successful Redis cache reads.",
		}),
		CacheMisses: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "cache_misses_total", Help: "Number of Redis cache misses.",
		}),
		CacheErrors: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "cache_errors_total", Help: "Number of Redis errors; analysis continues without cache.",
		}),
	}
	registry.MustRegister(
		m.HTTPRequests, m.HTTPDuration, m.Ingested, m.Anomalies,
		m.AnomalyRate, m.CacheHits, m.CacheMisses, m.CacheErrors,
	)
	return m
}
