package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"hybrid-ai-gateway/internal/platform/httpserver"
)

func TestTelemetryLogsTracesMetricsAndRedaction(t *testing.T) {
	var logBuf bytes.Buffer
	recorder := tracetest.NewInMemoryExporter()
	tel, err := New(Options{
		ServiceName:  "gateway-test",
		LogOutput:    &logBuf,
		SpanExporter: recorder,
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := tel.Shutdown(context.Background()); err != nil {
			t.Fatalf("Shutdown failed: %v", err)
		}
	}()

	handler := tel.Middleware(httpserver.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ok":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		case "/abort":
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("partial"))
			panic("post-commit-secret-panic")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}), 4096))

	// Request with sensitive query/headers must never leak them to logs or spans.
	req1 := httptest.NewRequest(http.MethodPost, "/ok?secret=top-secret-query", strings.NewReader(`{"prompt":"private prompt"}`))
	req1.Header.Set("Authorization", "Bearer hgw1_super_secret_token")
	req1.Header.Set("X-Request-ID", "spoofed-id")
	rec1 := httptest.NewRecorder()
	handler.ServeHTTP(rec1, req1)
	if rec1.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rec1.Code)
	}
	if rec1.Header().Get("X-Request-ID") == "spoofed-id" {
		t.Fatalf("spoofed X-Request-ID was not replaced")
	}

	// Post-commit panic must increment aborted metric while preserving 2xx status.
	req2 := httptest.NewRequest(http.MethodGet, "/abort", nil)
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("expected committed 200 preserved, got %d", rec2.Code)
	}

	// Verify log redaction and correlation fields.
	logs := logBuf.String()
	for _, forbidden := range []string{"top-secret-query", "private prompt", "hgw1_super_secret_token", "post-commit-secret-panic", "spoofed-id"} {
		if strings.Contains(logs, forbidden) {
			t.Fatalf("sensitive string %q leaked into logs: %s", forbidden, logs)
		}
	}
	lines := strings.Split(strings.TrimSpace(logs), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 structured log lines, got %d: %s", len(lines), logs)
	}
	var first, second map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil {
		t.Fatalf("invalid JSON log line 1: %v", err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &second); err != nil {
		t.Fatalf("invalid JSON log line 2: %v", err)
	}
	if first["request_id"] == "" || first["trace_id"] == "" || first["span_id"] == "" {
		t.Fatalf("missing correlation IDs in log: %+v", first)
	}
	if first["aborted"] != false || second["aborted"] != true {
		t.Fatalf("unexpected aborted flags: first=%v second=%v", first["aborted"], second["aborted"])
	}

	// Verify recorded OpenTelemetry spans without raw query or payload.
	spans := recorder.GetSpans()
	if len(spans) != 2 {
		t.Fatalf("expected 2 spans, got %d", len(spans))
	}
	for _, s := range spans {
		for _, attr := range s.Attributes {
			if strings.Contains(attr.Value.AsString(), "top-secret-query") || strings.Contains(attr.Value.AsString(), "private prompt") {
				t.Fatalf("sensitive payload leaked into span attribute %s", attr.Key)
			}
		}
	}

	// Verify concurrent Prometheus scrapes with bounded status_class labels.
	metricsHandler := tel.MetricsHandler()
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mRec := httptest.NewRecorder()
			metricsHandler.ServeHTTP(mRec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
			if mRec.Code != http.StatusOK {
				t.Errorf("expected 200 metrics scrape, got %d", mRec.Code)
			}
			body := mRec.Body.String()
			if !strings.Contains(body, `gateway_http_requests_total{status_class="2xx"} 2`) {
				t.Errorf("missing bounded 2xx counter in metrics:\n%s", body)
			}
			if !strings.Contains(body, `gateway_http_aborted_requests_total 1`) {
				t.Errorf("missing aborted counter in metrics:\n%s", body)
			}
			if !strings.Contains(body, `gateway_production_dispatch_enabled 0`) {
				t.Errorf("missing production_dispatch gauge in metrics:\n%s", body)
			}
		}()
	}
	wg.Wait()
}
