// M1-T02: real loopback HTTP checks for the upstream response byte boundary.
package provider_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/openai"
)

func TestResponseByteBudget(t *testing.T) {
	const body = `{"id":"fixture","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`
	for _, extra := range []bool{false, true} {
		t.Run(map[bool]string{false: "exact", true: "over_limit"}[extra], func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Content-Type", "application/json")
				if err := http.NewResponseController(w).Flush(); err != nil {
					return
				}
				_, _ = w.Write([]byte(body))
				if extra {
					_, _ = w.Write([]byte(" "))
				}
			}))
			defer upstream.Close()
			caps := inference.Capabilities{Chat: true, ContextTokens: 32, MaxOutputTokens: 8}
			client, err := openai.New(provider.Config{BaseURL: upstream.URL, Target: inference.Target{Identity: inference.Identity{ProviderID: "p", ModelID: "m", Version: "v", EndpointID: "e"}, ModelCapabilities: caps, EndpointCapabilities: caps}, AllowLoopbackHTTP: true, Timeout: time.Second, MaxResponseBytes: int64(len(body))})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			req := inference.ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now().Add(time.Second), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "fixture"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 1}}
			_, err = client.Complete(context.Background(), req, 1)
			if extra {
				var normalized *inference.ProviderError
				if !errors.As(err, &normalized) || normalized.Dispatch != inference.Confirmed {
					t.Fatalf("overflow lost certainty: %v", err)
				}
			} else if err != nil {
				t.Fatalf("exact byte budget rejected: %v", err)
			}
			if calls.Load() != 1 {
				t.Fatalf("calls=%d", calls.Load())
			}
		})
	}
}
