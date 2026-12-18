// M1-T02 registry and transport invariants.
package provider_test

import (
	"context"
	"errors"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/openai"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRegistryAndTransport(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(503)
	}))
	defer server.Close()
	caps := inference.Capabilities{Chat: true, ContextTokens: 100, MaxOutputTokens: 10}
	config := provider.Config{BaseURL: server.URL, APIKey: "fixture", Target: inference.Target{Identity: inference.Identity{ProviderID: "openai", ModelID: "m", Version: "v", EndpointID: "e"}, ModelCapabilities: caps, EndpointCapabilities: caps}, Timeout: time.Second, MaxResponseBytes: 1024, AllowLoopbackHTTP: true}
	client, err := openai.New(config)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	registry := provider.NewRegistry()
	if registry.Register(client) != nil {
		t.Fatal("registration")
	}
	if registry.Register(client) == nil {
		t.Fatal("duplicate")
	}
	if _, err := registry.Resolve(inference.Identity{}); err == nil {
		t.Fatal("unknown identity")
	}
	req := inference.ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now().Add(time.Second), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "x"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 1}}
	_, err = client.Complete(context.Background(), req, 1)
	var pe *inference.ProviderError
	if !errors.As(err, &pe) || pe.Dispatch != inference.Confirmed || calls.Load() != 1 {
		t.Fatalf("attempt invariant %v", err)
	}
	config.BaseURL = "http://example.com"
	if c, err := openai.New(config); err == nil {
		c.Close()
		t.Fatal("insecure endpoint")
	}
}

func TestSDKIgnoresAmbientCredentialAndHeaders(t *testing.T) {
	t.Setenv("OPENAI_API_KEY", "unselected-secret")
	t.Setenv("OPENAI_CUSTOM_HEADERS", "X-Unselected: forbidden")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer selected-fixture" || r.Header.Get("X-Unselected") != "" {
			t.Error("ambient credential or header escaped target binding")
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"id":"fixture","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	}))
	defer server.Close()
	caps := inference.Capabilities{Chat: true, ContextTokens: 16, MaxOutputTokens: 8}
	client, err := openai.New(provider.Config{BaseURL: server.URL, APIKey: "selected-fixture", Target: inference.Target{Identity: inference.Identity{ProviderID: "fixture", ModelID: "m", Version: "v", EndpointID: "e"}, ModelCapabilities: caps, EndpointCapabilities: caps}, Timeout: time.Second, MaxResponseBytes: 4096, AllowLoopbackHTTP: true})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	req := inference.ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now().Add(time.Second), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "fixture"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 1}}
	if _, err := client.Complete(context.Background(), req, 1); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatal("SDK made additional attempts")
	}
}
