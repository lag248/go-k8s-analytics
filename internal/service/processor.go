package service

import (
	"context"
	"errors"
	"math"
	"sync"
	"time"

	"go-stream-analytics/internal/analytics"
	"go-stream-analytics/internal/observability"
)

var ErrQueueFull = errors.New("event queue is full")

type MetricEvent struct {
	Timestamp  time.Time `json:"timestamp"`
	CPUPercent float64   `json:"cpu_percent"`
	RPS        float64   `json:"rps"`
}

type Snapshot struct {
	ProcessedEvents int64     `json:"processed_events"`
	WindowSize      int       `json:"window_size"`
	WindowLength    int       `json:"window_length"`
	RollingAverage  float64   `json:"rolling_average"`
	StandardDev     float64   `json:"standard_deviation"`
	LatestCPU       float64   `json:"latest_cpu_percent"`
	LatestRPS       float64   `json:"latest_rps"`
	LatestZScore    float64   `json:"latest_z_score"`
	LastIsAnomaly   bool      `json:"last_is_anomaly"`
	AnomalyCount    int64     `json:"anomaly_count"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type Processor struct {
	queue     chan MetricEvent
	window    *analytics.Window
	metrics   *observability.Metrics
	mu        sync.RWMutex
	state     Snapshot
	wg        sync.WaitGroup
	closeOnce sync.Once
}

func NewProcessor(queueSize int, metrics *observability.Metrics) *Processor {
	if queueSize < 1 {
		queueSize = 1
	}
	p := &Processor{
		queue:   make(chan MetricEvent, queueSize),
		window:  analytics.NewWindow(analytics.DefaultWindowSize),
		metrics: metrics,
		state:   Snapshot{WindowSize: analytics.DefaultWindowSize},
	}
	p.wg.Add(1)
	go p.run()
	return p
}

func (p *Processor) Submit(ctx context.Context, event MetricEvent) error {
	select {
	case p.queue <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		return ErrQueueFull
	}
}

func (p *Processor) run() {
	defer p.wg.Done()
	for event := range p.queue {
		p.mu.Lock()
		score, ready := p.window.ZScore(event.RPS)
		mean, stddev, hasHistory := p.window.Stats()
		anomaly := ready && math.Abs(score) > analytics.DefaultThreshold
		p.window.Add(event.RPS)

		p.state.ProcessedEvents++
		p.state.WindowLength = p.window.Len()
		if hasHistory {
			p.state.RollingAverage = mean
			p.state.StandardDev = stddev
		}
		p.state.LatestCPU = event.CPUPercent
		p.state.LatestRPS = event.RPS
		p.state.LatestZScore = score
		p.state.LastIsAnomaly = anomaly
		p.state.UpdatedAt = event.Timestamp
		if anomaly {
			p.state.AnomalyCount++
		}
		events := p.state.ProcessedEvents
		anomalies := p.state.AnomalyCount
		p.mu.Unlock()

		p.metrics.Ingested.Inc()
		if anomaly {
			p.metrics.Anomalies.Inc()
		}
		if events > 0 {
			p.metrics.AnomalyRate.Set(float64(anomalies) / float64(events))
		}
	}
}

// Analyze recalculates the current rolling statistics from the retained data.
// It is used by /analyze?cache=false and when Redis has no cached result.
func (p *Processor) Analyze() Snapshot {
	p.mu.RLock()
	snapshot := p.state
	values := p.window.Values()
	p.mu.RUnlock()

	if len(values) == 0 {
		return snapshot
	}
	latest := values[len(values)-1]
	reference := analytics.NewWindow(analytics.DefaultWindowSize)
	start := len(values) - 1 - analytics.DefaultWindowSize
	if start < 0 {
		start = 0
	}
	for _, value := range values[start : len(values)-1] {
		reference.Add(value)
	}
	if mean, stddev, ok := reference.Stats(); ok {
		snapshot.RollingAverage = mean
		snapshot.StandardDev = stddev
	}
	snapshot.LatestRPS = latest
	if score, ready := reference.ZScore(latest); ready {
		snapshot.LatestZScore = score
		snapshot.LastIsAnomaly = math.Abs(score) > analytics.DefaultThreshold
	} else {
		snapshot.LatestZScore = 0
		snapshot.LastIsAnomaly = false
	}
	return snapshot
}

func (p *Processor) Snapshot() Snapshot {
	p.mu.RLock()
	defer p.mu.RUnlock()
	return p.state
}

func (p *Processor) Close() {
	p.closeOnce.Do(func() {
		close(p.queue)
		p.wg.Wait()
	})
}
