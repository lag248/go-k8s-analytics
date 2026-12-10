package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/pprof"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/redis/go-redis/v9"

	"go-stream-analytics/internal/observability"
	"go-stream-analytics/internal/service"
)

const analysisCachePrefix = "go-service:analysis:"

type Server struct {
	processor *service.Processor
	redis     *redis.Client
	metrics   *observability.Metrics
	cacheTTL  time.Duration
	cacheKey  string
}

type analysisResponse struct {
	service.Snapshot
	CacheHit bool `json:"cache_hit"`
}

func New(processor *service.Processor, redisClient *redis.Client, metrics *observability.Metrics, cacheTTL time.Duration) *Server {
	if cacheTTL <= 0 {
		cacheTTL = 5 * time.Second
	}
	hostname, err := os.Hostname()
	if err != nil || hostname == "" {
		hostname = "local"
	}
	return &Server{
		processor: processor,
		redis:     redisClient,
		metrics:   metrics,
		cacheTTL:  cacheTTL,
		cacheKey:  analysisCachePrefix + hostname,
	}
}

func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /ingest", s.ingest)
	mux.HandleFunc("GET /analyze", s.analyze)
	mux.HandleFunc("GET /stats", s.stats)
	mux.HandleFunc("GET /healthz", s.health)
	mux.HandleFunc("GET /readyz", s.health)
	mux.Handle("GET /metrics", promhttp.HandlerFor(s.metrics.Registry, promhttp.HandlerOpts{}))

	// pprof is included for controlled profiling in the laboratory.
	mux.HandleFunc("GET /debug/pprof/", pprof.Index)
	mux.HandleFunc("GET /debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("GET /debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("GET /debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("GET /debug/pprof/trace", pprof.Trace)
	return s.instrument(mux)
}

func (s *Server) ingest(w http.ResponseWriter, r *http.Request) {
	var event service.MetricEvent
	decoder := json.NewDecoder(io.LimitReader(r.Body, 1<<20))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&event); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON payload: "+err.Error())
		return
	}
	if event.CPUPercent < 0 || event.CPUPercent > 100 || event.RPS < 0 {
		writeError(w, http.StatusBadRequest, "cpu_percent must be 0..100 and rps must be non-negative")
		return
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	if err := s.processor.Submit(r.Context(), event); err != nil {
		if errors.Is(err, service.ErrQueueFull) {
			writeError(w, http.StatusTooManyRequests, "processing queue is full; retry later")
			return
		}
		writeError(w, http.StatusRequestTimeout, err.Error())
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(map[string]any{"accepted": true})
}

func (s *Server) analyze(w http.ResponseWriter, r *http.Request) {
	useCache := strings.ToLower(r.URL.Query().Get("cache")) != "false"
	if useCache {
		ctx, cancel := context.WithTimeout(r.Context(), 150*time.Millisecond)
		defer cancel()
		raw, err := s.redis.Get(ctx, s.cacheKey).Bytes()
		if err == nil {
			var snapshot service.Snapshot
			if json.Unmarshal(raw, &snapshot) == nil {
				s.metrics.CacheHits.Inc()
				writeJSON(w, http.StatusOK, analysisResponse{Snapshot: snapshot, CacheHit: true})
				return
			}
			s.metrics.CacheErrors.Inc()
		} else {
			s.metrics.CacheMisses.Inc()
			if !errors.Is(err, redis.Nil) {
				s.metrics.CacheErrors.Inc()
				log.Printf("redis cache read failed; computing without cache: %v", err)
			}
		}
		snapshot := s.processor.Analyze()
		if encoded, marshalErr := json.Marshal(snapshot); marshalErr == nil {
			setCtx, setCancel := context.WithTimeout(r.Context(), 150*time.Millisecond)
			if setErr := s.redis.Set(setCtx, s.cacheKey, encoded, s.cacheTTL).Err(); setErr != nil {
				s.metrics.CacheErrors.Inc()
				log.Printf("redis cache write failed: %v", setErr)
			}
			setCancel()
		}
		writeJSON(w, http.StatusOK, analysisResponse{Snapshot: snapshot, CacheHit: false})
		return
	}

	writeJSON(w, http.StatusOK, analysisResponse{Snapshot: s.processor.Analyze(), CacheHit: false})
}

func (s *Server) stats(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.processor.Snapshot())
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) instrument(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		path := metricPath(r.URL.Path)
		s.metrics.HTTPRequests.WithLabelValues(r.Method, path, strconv.Itoa(sw.status)).Inc()
		s.metrics.HTTPDuration.WithLabelValues(r.Method, path).Observe(time.Since(started).Seconds())
	})
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

func metricPath(path string) string {
	switch path {
	case "/ingest", "/analyze", "/stats", "/healthz", "/readyz", "/metrics":
		return path
	default:
		if strings.HasPrefix(path, "/debug/pprof") {
			return "/debug/pprof"
		}
		return "/other"
	}
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}
