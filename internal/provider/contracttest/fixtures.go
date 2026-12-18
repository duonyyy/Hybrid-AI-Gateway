// M1-T02 provider implementation. No routing or billing.

// Package contracttest supplies isolated, charge-free upstream fixtures.
package contracttest

import (
	"context"
	"encoding/json"
	"errors"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type Constructor func(provider.Config) (*provider.Client, error)
type Fixture struct {
	Response   string
	Stream     string
	Path       string
	AuthHeader string
}

func Run(t *testing.T, newClient Constructor, f Fixture) {
	t.Helper()
	for _, scenario := range []string{"completion", "stream", "missing_usage", "malformed", "429", "502", "503", "stream_truncated", "stream_error", "redirect", "cancelled", "timeout", "unsupported"} {
		t.Run(scenario, func(t *testing.T) {
			var count atomic.Int32
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				count.Add(1)
				expectedPath := f.Path
				if strings.HasPrefix(scenario, "stream") {
					expectedPath = strings.ReplaceAll(expectedPath, ":generateContent", ":streamGenerateContent")
				}
				if r.URL.Path != expectedPath {
					t.Errorf("path %s", r.URL.Path)
				}
				if r.Header.Get(f.AuthHeader) == "" {
					t.Error("missing selected credential")
				}
				var body map[string]json.RawMessage
				if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
					t.Error(err)
				}
				switch scenario {
				case "429":
					w.WriteHeader(429)
					return
				case "502":
					w.WriteHeader(502)
					return
				case "503":
					w.WriteHeader(503)
					return
				case "redirect":
					w.Header().Set("Location", "http://127.0.0.1:1/private")
					w.WriteHeader(307)
					return
				case "timeout":
					<-r.Context().Done()
					return
				case "malformed":
					w.Write([]byte(`{"choices":`))
					return
				case "stream_truncated":
					w.Header().Set("Content-Type", "text/event-stream")
					// A partial event after a valid finish is still an interrupted stream.
					fixture := strings.ReplaceAll(f.Stream, "data: [DONE]\n\n", "")
					fixture = strings.ReplaceAll(fixture, "data: {\"type\":\"message_stop\"}\n\n", "")
					w.Write([]byte(fixture + "data: {"))
					return
				case "stream_error":
					w.Header().Set("Content-Type", "text/event-stream")
					w.Write([]byte("data: {\"error\":{\"message\":\"private upstream text\"}}\n\n"))
					return
				case "stream":
					w.Header().Set("Content-Type", "text/event-stream")
					w.Write([]byte(f.Stream))
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(f.Response))
			}))
			defer server.Close()
			caps := inference.Capabilities{Chat: true, Streaming: true, ContextTokens: 100, MaxOutputTokens: 20}
			config := provider.Config{BaseURL: server.URL, APIKey: "fixture-only", Target: inference.Target{Identity: inference.Identity{ProviderID: "fixture", ModelID: "fixture-model", Version: "fixture-v1", EndpointID: "fixture-endpoint"}, ModelCapabilities: caps, EndpointCapabilities: caps}, Timeout: time.Second, MaxResponseBytes: 1 << 20, AllowLoopbackHTTP: true}
			client, err := newClient(config)
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			req := inference.ChatRequest{RequestID: "request", Model: "fixture-model", Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "fixture"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 10}, Deadline: time.Now().Add(time.Second)}
			ctx := context.Background()
			if scenario == "cancelled" {
				c, cancel := context.WithCancel(ctx)
				cancel()
				ctx = c
			}
			if scenario == "timeout" {
				req.Deadline = time.Now().Add(30 * time.Millisecond)
			}
			if scenario == "unsupported" {
				req.Tools = []inference.ToolDefinition{{Name: "tool", Parameters: json.RawMessage(`{"type":"object"}`)}}
			}
			if strings.HasPrefix(scenario, "stream") {
				req.Stream = true
				terminal := 0
				err = client.Stream(ctx, req, 1, func(e inference.StreamEvent) error {
					if e.Kind == inference.TerminalSuccess {
						terminal++
					}
					return inference.ValidateEvent(e)
				})
				if scenario != "stream" {
					if err == nil || terminal != 0 {
						t.Fatalf("interrupted stream succeeded: %v, terminal=%d", err, terminal)
					}
				} else if err != nil || terminal != 1 {
					t.Fatalf("terminal=%d error=%v", terminal, err)
				}
			} else {
				out, e := client.Complete(ctx, req, 1)
				err = e
				switch scenario {
				case "completion", "missing_usage":
					if err != nil || len(out.Choices) != 1 {
						t.Fatalf("completion error %v", err)
					}
					if out.Usage.InputTokens != nil || out.Usage.OutputTokens != nil {
						t.Fatal("missing usage became measured")
					}
				default:
					if err == nil {
						t.Fatal("expected failure")
					}
					var pe *inference.ProviderError
					if !errors.As(err, &pe) {
						t.Fatalf("unsafe error type %T", err)
					}
					if scenario == "429" || scenario == "502" || scenario == "503" {
						if pe.Dispatch != inference.Confirmed {
							t.Fatal("response certainty lost")
						}
					}
				}
			}
			expected := int32(1)
			if scenario == "cancelled" || scenario == "unsupported" {
				expected = 0
			}
			if count.Load() != expected {
				t.Fatalf("upstream attempts=%d expected=%d", count.Load(), expected)
			}
		})
	}
}
