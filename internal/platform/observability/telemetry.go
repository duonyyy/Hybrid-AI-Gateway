// Package observability provides private-registry Prometheus metrics,
// OpenTelemetry tracing without raw payload attributes, and structured JSON logging.
package observability

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
	"hybrid-ai-gateway/internal/platform/httpserver"
)

const defaultScrapeTimeout = 3 * time.Second

// Options configures a per-application Telemetry instance.
type Options struct {
	ServiceName   string
	LogOutput     io.Writer
	Logger        *slog.Logger
	SpanExporter  sdktrace.SpanExporter
	ScrapeTimeout time.Duration
}

// Telemetry owns isolated logging, tracing, and Prometheus metric instruments.
type Telemetry struct {
	Logger         *slog.Logger
	TracerProvider *sdktrace.TracerProvider
	Tracer         trace.Tracer
	Registry       *prometheus.Registry
	scrapeTimeout  time.Duration

	requestsTotal prometheus.CounterVec
	abortedTotal  prometheus.Counter
	durationSecs  prometheus.HistogramVec
	prodDispatch  prometheus.Gauge
}

// New constructs an isolated Telemetry bundle with a private Prometheus registry
// and per-instance OpenTelemetry TracerProvider.
func New(opts Options) (*Telemetry, error) {
	if opts.ServiceName == "" {
		opts.ServiceName = "hybrid-ai-gateway"
	}
	if opts.ScrapeTimeout <= 0 {
		opts.ScrapeTimeout = defaultScrapeTimeout
	}
	logger := opts.Logger
	if logger == nil {
		out := opts.LogOutput
		if out == nil {
			out = os.Stdout
		}
		logger = slog.New(slog.NewJSONHandler(out, nil))
	}

	res, err := resource.New(context.Background(),
		resource.WithAttributes(attribute.String("service.name", opts.ServiceName)),
	)
	if err != nil {
		return nil, err
	}
	tpOpts := []sdktrace.TracerProviderOption{sdktrace.WithResource(res)}
	if opts.SpanExporter != nil {
		tpOpts = append(tpOpts, sdktrace.WithSyncer(opts.SpanExporter))
	}
	tp := sdktrace.NewTracerProvider(tpOpts...)

	reg := prometheus.NewRegistry()
	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	requestsTotal := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "gateway_http_requests_total",
		Help: "Total HTTP requests processed by bounded status class.",
	}, []string{"status_class"})

	abortedTotal := prometheus.NewCounter(prometheus.CounterOpts{
		Name: "gateway_http_aborted_requests_total",
		Help: "Total HTTP requests aborted after response commitment or context cancellation.",
	})

	durationSecs := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gateway_http_request_duration_seconds",
		Help:    "HTTP request duration in seconds by bounded status class.",
		Buckets: prometheus.DefBuckets,
	}, []string{"status_class"})

	prodDispatch := prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "gateway_production_dispatch_enabled",
		Help: "Whether public production inference dispatch is enabled (1) or disabled (0).",
	})
	prodDispatch.Set(0)

	reg.MustRegister(requestsTotal, abortedTotal, durationSecs, prodDispatch)

	return &Telemetry{
		Logger:         logger,
		TracerProvider: tp,
		Tracer:         tp.Tracer(opts.ServiceName),
		Registry:       reg,
		scrapeTimeout:  opts.ScrapeTimeout,
		requestsTotal:  *requestsTotal,
		abortedTotal:   abortedTotal,
		durationSecs:   *durationSecs,
		prodDispatch:   prodDispatch,
	}, nil
}

// Middleware instruments requests with server-generated request IDs, OpenTelemetry spans,
// bounded Prometheus metrics, and redacted JSON access logs (no path, query, body, or credentials).
func (t *Telemetry) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		reqID := httpserver.RequestIDFromContext(r.Context())
		if reqID == "" {
			var err error
			reqID, err = newRequestUUID()
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"unavailable","message":"request identity unavailable"}}`))
				return
			}
		}
		w.Header().Set("X-Request-ID", reqID)
		ctx := httpserver.WithRequestID(r.Context(), reqID)

		ctx, span := t.Tracer.Start(ctx, "http.request",
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(attribute.String("http.request.method", r.Method)),
		)
		defer span.End()

		tracker, ok := w.(*httpserver.ResponseTracker)
		if !ok {
			tracker = httpserver.NewResponseTracker(w)
		}

		r = r.WithContext(ctx)
		defer func() {
			duration := time.Since(start)
			status := tracker.Status()
			aborted := tracker.Aborted() || (r.Context().Err() != nil && !tracker.Committed())
			class := statusClass(status)

			span.SetAttributes(
				attribute.Int("http.response.status_code", status),
				attribute.Bool("gateway.aborted", aborted),
			)
			if status >= 500 || aborted {
				span.SetStatus(codes.Error, "request failed or aborted")
			}

			t.requestsTotal.WithLabelValues(class).Inc()
			t.durationSecs.WithLabelValues(class).Observe(duration.Seconds())
			if aborted {
				t.abortedTotal.Inc()
			}

			sc := span.SpanContext()
			t.Logger.Info("http_request",
				"request_id", reqID,
				"trace_id", sc.TraceID().String(),
				"span_id", sc.SpanID().String(),
				"method", r.Method,
				"status", status,
				"status_class", class,
				"aborted", aborted,
				"duration_ms", duration.Milliseconds(),
			)
		}()

		next.ServeHTTP(tracker, r)
	})
}

// MetricsHandler returns a Prometheus scrape handler with bounded scrape timeout.
func (t *Telemetry) MetricsHandler() http.Handler {
	h := promhttp.HandlerFor(t.Registry, promhttp.HandlerOpts{
		Timeout: t.scrapeTimeout,
	})
	return http.TimeoutHandler(h, t.scrapeTimeout, "metrics scrape timeout")
}

// Shutdown flushes and shuts down the TracerProvider cleanly.
func (t *Telemetry) Shutdown(ctx context.Context) error {
	if t == nil || t.TracerProvider == nil {
		return nil
	}
	return t.TracerProvider.Shutdown(ctx)
}

func statusClass(status int) string {
	switch {
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 300 && status < 400:
		return "3xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500 && status < 600:
		return "5xx"
	default:
		return "other"
	}
}

func newRequestUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
