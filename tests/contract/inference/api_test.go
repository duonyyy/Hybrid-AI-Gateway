// FILE SPECIFICATION — L2 STANDARD
// Path: tests/contract/inference/api_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify OpenAI-compatible wire schemas, errors and supported capabilities.
//
// Boundaries / invariants:
// Use controlled fixtures; no real public billable dispatch.
//
// Dependency boundary:
// Owning public contracts and appropriate real dependencies or explicitly controlled fixtures; no production side effects.
//
// Verification expectations:
// Test malformed requests, unsupported fields and normalized responses.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/platform/observability"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/openai"
)

type correlationWriter struct{ *httptest.ResponseRecorder }

func (*correlationWriter) SetReadDeadline(time.Time) error  { return nil }
func (*correlationWriter) SetWriteDeadline(time.Time) error { return nil }

func TestRequestIDCorrelatesResponseAndAccessLog(t *testing.T) {
	for _, streaming := range []bool{false, true} {
		t.Run(fmt.Sprint(streaming), func(t *testing.T) {
			var logs bytes.Buffer
			tel, err := observability.New(observability.Options{LogOutput: &logs})
			if err != nil {
				t.Fatal(err)
			}
			defer tel.Shutdown(context.Background())
			fixture := newIntegration(t, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(429) })
			var contextID string
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				contextID = httpserver.RequestIDFromContext(r.Context())
				fixture.handler.ServeHTTP(w, r)
			})
			request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(fmt.Sprintf(`{"model":"fixture","messages":[{"role":"user","content":"fixture"}],"stream":%t}`, streaming)))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set("X-Request-ID", "spoofed")
			response := httptest.NewRecorder()
			tel.Middleware(httpserver.Middleware(handler, 1<<20)).ServeHTTP(&correlationWriter{response}, request)
			var payload struct {
				RequestID string `json:"request_id"`
			}
			if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}
			var access struct {
				RequestID string `json:"request_id"`
			}
			if err := json.Unmarshal(bytes.TrimSpace(logs.Bytes()), &access); err != nil {
				t.Fatal(err)
			}
			if response.Code != 429 || contextID == "" || contextID == "spoofed" || response.Header().Get("X-Request-ID") != contextID || payload.RequestID != contextID || access.RequestID != contextID {
				t.Fatalf("correlation lost: context=%q header=%q body=%q log=%q", contextID, response.Header().Get("X-Request-ID"), payload.RequestID, access.RequestID)
			}
		})
	}
}

type isolatedBackend struct{ *provider.Client }

func (isolatedBackend) FixtureOnly() bool { return true }

type integrationFixture struct {
	handler  *inference.Handler
	client   *provider.Client
	upstream *httptest.Server
	calls    *atomic.Int32
}

func newIntegration(t *testing.T, respond http.HandlerFunc) integrationFixture {
	t.Helper()
	count := &atomic.Int32{}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { count.Add(1); respond(w, r) }))
	t.Cleanup(upstream.Close)
	caps := inference.Capabilities{Chat: true, Streaming: true, Embeddings: true, Tools: true, ContextTokens: 1024, MaxOutputTokens: 512}
	client, err := openai.New(provider.Config{BaseURL: upstream.URL, APIKey: "isolated-fixture-key", Target: inference.Target{Identity: inference.Identity{ProviderID: "fixture", ModelID: "fixture", Version: "v1", EndpointID: "httptest"}, ModelCapabilities: caps, EndpointCapabilities: caps}, Timeout: time.Second, MaxResponseBytes: 1 << 20, AllowLoopbackHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	service, err := inference.NewFixtureService(isolatedBackend{client}, func(context.Context, inference.ChatRequest) (int64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	handler, err := inference.NewHandler(service, inference.DefaultHTTPOptions())
	if err != nil {
		t.Fatal(err)
	}
	return integrationFixture{handler: handler, client: client, upstream: upstream, calls: count}
}

func post(t *testing.T, url, body string) (*http.Response, string) {
	t.Helper()
	response, err := http.Post(url, "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response, string(raw)
}

func TestAPIControlledIntegration(t *testing.T) {
	fixture := newIntegration(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/embeddings" {
			io.WriteString(w, `{"data":[{"index":0,"embedding":[0.1,0.2]}]}`)
			return
		}
		io.WriteString(w, `{"id":"fixture-upstream","choices":[{"index":0,"message":{"role":"assistant","content":"fixture"},"finish_reason":"stop"}]}`)
	})
	gateway := httptest.NewServer(fixture.handler)
	defer gateway.Close()
	response, body := post(t, gateway.URL+"/v1/chat/completions", `{"model":"fixture","messages":[{"role":"user","content":"fixture"}],"max_tokens":8}`)
	if response.StatusCode != 200 || !strings.Contains(body, `"object":"chat.completion"`) || !strings.Contains(body, `"usage":null`) {
		t.Fatalf("wire mismatch %d %s", response.StatusCode, body)
	}
	response, body = post(t, gateway.URL+"/v1/embeddings", `{"model":"fixture","input":"fixture"}`)
	if response.StatusCode != 200 || !strings.Contains(body, `"embedding":[0.1,0.2]`) {
		t.Fatalf("embedding %d %s", response.StatusCode, body)
	}
	if fixture.calls.Load() != 2 {
		t.Fatal("unexpected upstream attempt count")
	}
}

func TestPublicDispatchDisabled(t *testing.T) {
	handler, err := inference.NewHandler(inference.NewService(), inference.DefaultHTTPOptions())
	if err != nil {
		t.Fatal(err)
	}
	gateway := httptest.NewServer(handler)
	defer gateway.Close()
	response, body := post(t, gateway.URL+"/v1/chat/completions", `{"model":"cloud","messages":[{"role":"user","content":"fixture"}]}`)
	if response.StatusCode != 503 || !strings.Contains(body, "inference_disabled") {
		t.Fatal("public billable gate opened")
	}
}
