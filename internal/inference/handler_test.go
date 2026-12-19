// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/handler_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify handler.go: translate OpenAI-compatible HTTP requests and write normalized responses or SSE.
//
// Boundaries / invariants:
// Preserve the production contract: Delegate execution; never expose production before activation or retry postcommit. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test validation, error shapes, commit and disconnect.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference_test

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
)

type deadlineWriter struct{ *httptest.ResponseRecorder }

func (*deadlineWriter) SetWriteDeadline(time.Time) error { return nil }
func (*deadlineWriter) SetReadDeadline(time.Time) error  { return nil }

func requestHandler(t *testing.T, backend *fixtureBackend, raw string, options inference.HTTPOptions) *httptest.ResponseRecorder {
	t.Helper()
	handler, err := inference.NewHandler(fixtureService(t, backend), options)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequest(http.MethodPost, "/v1/chat/completions", strings.NewReader(raw))
	request.Header.Set("Content-Type", "application/json")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(&deadlineWriter{recorder}, request)
	return recorder
}

func TestRequestRejectionsAndBodyBound(t *testing.T) {
	for _, raw := range []string{`null`, `{} {}`, `{"unknown":1}`, `{"model":"fixture","messages":[],"n":2}`, `{"model":"fixture","messages":[{"role":"user","content":"x","unknown":true}]}`} {
		backend := &fixtureBackend{}
		result := requestHandler(t, backend, raw, inference.DefaultHTTPOptions())
		if result.Code != 400 || backend.calls.Load() != 0 {
			t.Fatalf("invalid request dispatched: %d", result.Code)
		}
	}
	options := inference.DefaultHTTPOptions()
	options.MaxRequestBytes = 8
	if result := requestHandler(t, &fixtureBackend{}, `{"model":"fixture"}`, options); result.Code != 413 {
		t.Fatalf("bound %d", result.Code)
	}
}

func TestStreamTerminalAndFailures(t *testing.T) {
	raw := `{"model":"fixture","messages":[{"role":"user","content":"x"}],"stream":true}`
	for _, scenario := range []string{"normal", "precommit", "postcommit", "missing_terminal", "late_error", "unknown_usage", "tool"} {
		t.Run(scenario, func(t *testing.T) {
			backend := &fixtureBackend{stream: func(ctx context.Context, emit func(inference.StreamEvent) error) error {
				if scenario == "precommit" {
					return &inference.ProviderError{Code: "rate_limited", HTTPStatus: 429}
				}
				event := inference.StreamEvent{Kind: inference.ContentDelta, Content: &inference.Content{Type: "text", Text: "Tiếng Việt"}}
				if scenario == "tool" {
					event = inference.StreamEvent{Kind: inference.ToolDelta, Tool: &inference.ToolCallDelta{Index: 0, ID: "call", Name: "lookup", Arguments: "{}"}}
				}
				if err := emit(event); err != nil {
					return err
				}
				if scenario == "postcommit" {
					return errors.New("private secret upstream failure")
				}
				if scenario == "unknown_usage" {
					if err := emit(inference.StreamEvent{Kind: inference.UsageEvent, Usage: &inference.Usage{}}); err != nil {
						return err
					}
				}
				if err := emit(inference.StreamEvent{Kind: inference.Finish, FinishReason: inference.FinishStop}); err != nil {
					return err
				}
				if scenario == "missing_terminal" {
					return nil
				}
				if err := emit(inference.StreamEvent{Kind: inference.TerminalSuccess}); err != nil {
					return err
				}
				if scenario == "late_error" {
					return errors.New("failure after terminal callback")
				}
				return nil
			}}
			result := requestHandler(t, backend, raw, inference.DefaultHTTPOptions())
			if backend.calls.Load() != 1 {
				t.Fatal("repeated upstream")
			}
			if scenario == "precommit" {
				if result.Code != 429 || strings.Contains(result.Body.String(), "[DONE]") {
					t.Fatal(result.Body.String())
				}
				return
			}
			successful := scenario == "normal" || scenario == "tool" || scenario == "unknown_usage"
			if strings.Contains(result.Body.String(), "[DONE]") != successful {
				t.Fatalf("terminal mismatch: %s", result.Body.String())
			}
			if strings.Contains(result.Body.String(), "private secret") {
				t.Fatal("raw error leak")
			}
			if scenario == "tool" && !strings.Contains(result.Body.String(), "tool_calls") {
				t.Fatal("tool delta lost")
			}
		})
	}
}

func TestIdleTimeoutCancelsUpstream(t *testing.T) {
	cancelled := false
	backend := &fixtureBackend{stream: func(ctx context.Context, _ func(inference.StreamEvent) error) error {
		<-ctx.Done()
		cancelled = true
		return ctx.Err()
	}}
	options := inference.DefaultHTTPOptions()
	options.IdleTimeout = time.Millisecond
	result := requestHandler(t, backend, `{"model":"fixture","messages":[{"role":"user","content":"x"}],"stream":true}`, options)
	if !cancelled || strings.Contains(result.Body.String(), "[DONE]") {
		t.Fatal("idle cancellation failed")
	}
}

func TestSlowSocketConsumerStopsProducer(t *testing.T) {
	stopped := make(chan error, 1)
	backend := &fixtureBackend{stream: func(ctx context.Context, emit func(inference.StreamEvent) error) error {
		event := inference.StreamEvent{Kind: inference.ContentDelta, Content: &inference.Content{Type: "text", Text: strings.Repeat("x", 64<<10)}}
		for {
			if err := emit(event); err != nil {
				stopped <- err
				return err
			}
		}
	}}
	options := inference.DefaultHTTPOptions()
	options.WriteTimeout = 100 * time.Millisecond
	options.RequestTimeout = 2 * time.Second
	handler, err := inference.NewHandler(fixtureService(t, backend), options)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(handler)
	defer server.Close()
	address, err := net.ResolveTCPAddr("tcp", server.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialTCP("tcp", nil, address)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if err := conn.SetReadBuffer(1024); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetWriteDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	body := `{"model":"fixture","messages":[{"role":"user","content":"x"}],"stream":true}`
	request := httptest.NewRequest(http.MethodPost, server.URL+"/v1/chat/completions", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if err := request.Write(conn); err != nil {
		t.Fatal(err)
	}
	// Never read the socket: synchronous writes must stop the producer on deadline.
	select {
	case err := <-stopped:
		if err == nil || errors.Is(err, io.EOF) {
			t.Fatalf("slow consumer falsely succeeded: %v", err)
		}
	case <-time.After(4 * time.Second):
		t.Fatal("slow consumer left producer running")
	}
	if backend.calls.Load() != 1 {
		t.Fatal("slow consumer triggered replay")
	}
}
