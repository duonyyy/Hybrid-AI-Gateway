package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"time"
	"unicode/utf8"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/openai"
)

type fixtureBackend struct{ *provider.Client }

func (fixtureBackend) FixtureOnly() bool { return true }

// startFixture binds a synthetic upstream exclusively to an ephemeral loopback port.
// It accepts no remote endpoint, API key or model configuration.
func startFixture() (*inference.Service, func(), error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	upstream := httpserver.New(http.HandlerFunc(fixtureResponse))
	go func() { _ = upstream.Serve(listener) }()
	caps := inference.Capabilities{Chat: true, Streaming: true, Embeddings: true, Sampling: true, ContextTokens: 8192, MaxOutputTokens: 1024}
	client, err := openai.New(provider.Config{BaseURL: "http://" + listener.Addr().String(), APIKey: "local-fixture-only",
		Target:  inference.Target{Identity: inference.Identity{ProviderID: "fixture", ModelID: "fixture", Version: "fixture-v1", EndpointID: "in-process-loopback"}, ModelCapabilities: caps, EndpointCapabilities: caps},
		Timeout: 60 * time.Second, MaxResponseBytes: 1 << 20, AllowLoopbackHTTP: true})
	if err != nil {
		_ = upstream.Close()
		return nil, nil, err
	}
	cleanup := func() { client.Close(); _ = upstream.Close() }
	count := func(ctx context.Context, request inference.ChatRequest) (int64, error) {
		// Fixture accounting uses Unicode code points as synthetic units, not model tokens.
		var units int64
		for _, message := range request.Messages {
			for _, part := range message.Content {
				units += int64(utf8.RuneCountInString(part.Text))
			}
		}
		return units, ctx.Err()
	}
	service, err := inference.NewFixtureService(fixtureBackend{client}, count)
	if err != nil {
		cleanup()
		return nil, nil, err
	}
	return service, cleanup, nil
}

func fixtureResponse(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(405)
		return
	}
	defer r.Body.Close()
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20))
	if r.URL.Path == "/embeddings" {
		var request struct {
			Input []string `json:"input"`
		}
		if decoder.Decode(&request) != nil {
			w.WriteHeader(400)
			return
		}
		vectors := make([]any, 0, len(request.Input))
		for index, text := range request.Input {
			vectors = append(vectors, map[string]any{"index": index, "embedding": []float64{float64(utf8.RuneCountInString(text)), 1}})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"object": "list", "model": "fixture", "data": vectors})
		return
	}
	if r.URL.Path != "/chat/completions" {
		http.NotFound(w, r)
		return
	}
	var request struct {
		Stream bool `json:"stream"`
	}
	if decoder.Decode(&request) != nil {
		w.WriteHeader(400)
		return
	}
	text := "Local fixture response. This synthetic payload checks API and streaming plumbing."
	if !request.Stream {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"id": "fixture-local", "choices": []any{map[string]any{"index": 0, "message": map[string]any{"role": "assistant", "content": text}, "finish_reason": "stop"}}})
		return
	}
	controller := http.NewResponseController(w)
	if controller.SetWriteDeadline(time.Now().Add(5*time.Second)) != nil {
		w.WriteHeader(503)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	for _, delta := range []string{"Local fixture response. ", "This synthetic payload checks API and streaming plumbing."} {
		payload, err := json.Marshal(map[string]any{"choices": []any{map[string]any{"index": 0, "delta": map[string]any{"content": delta}, "finish_reason": nil}}})
		if err != nil {
			return
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", payload); err != nil {
			return
		}
		if controller.Flush() != nil {
			return
		}
	}
	_, err := fmt.Fprint(w, "data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"stop\"}]}\n\ndata: [DONE]\n\n")
	if err == nil {
		_ = controller.Flush()
	}
}
