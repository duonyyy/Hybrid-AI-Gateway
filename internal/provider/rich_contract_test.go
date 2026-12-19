// M1-T02: tool, image, usage and streaming contracts across real loopback HTTP.
package provider_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/anthropic"
	"hybrid-ai-gateway/internal/provider/compatible"
	"hybrid-ai-gateway/internal/provider/gemini"
	"hybrid-ai-gateway/internal/provider/openai"
)

func TestRichHTTPContracts(t *testing.T) {
	type constructor func(provider.Config) (*provider.Client, error)
	frames := func(values ...string) string {
		var result strings.Builder
		for _, value := range values {
			result.WriteString("data: " + value + "\n\n")
		}
		return result.String()
	}
	openAIResponse := `{"id":"fixture","choices":[{"index":0,"message":{"role":"assistant","content":"Tiếng Việt","tool_calls":[{"id":"call","type":"function","function":{"name":"lookup","arguments":"{}"}}]},"finish_reason":"tool_calls"}],"usage":{"prompt_tokens":0,"completion_tokens":2}}`
	openAIStream := frames(
		`{"choices":[{"index":0,"delta":{"content":"Tiếng Việt","tool_calls":[{"index":0,"id":"call","type":"function","function":{"name":"lookup","arguments":"{}"}}]}}]}`,
		`{"choices":[{"index":0,"delta":{},"finish_reason":"tool_calls"}]}`,
		`{"choices":[],"usage":{"prompt_tokens":0,"completion_tokens":2}}`, "[DONE]")
	tests := []struct {
		name                         string
		newClient                    constructor
		response, stream, path, auth string
	}{
		{"openai", openai.New, openAIResponse, openAIStream, "/chat/completions", "Authorization"},
		{"anthropic", anthropic.New,
			`{"id":"fixture","role":"assistant","content":[{"type":"text","text":"Tiếng Việt"},{"type":"tool_use","id":"call","name":"lookup","input":{}}],"stop_reason":"tool_use","usage":{"input_tokens":0,"output_tokens":2}}`,
			frames(`{"type":"message_start","message":{"id":"fixture","role":"assistant","usage":{"input_tokens":0}}}`,
				`{"type":"content_block_start","index":0,"content_block":{"type":"text","text":"Tiếng Việt"}}`,
				`{"type":"content_block_stop","index":0}`,
				`{"type":"content_block_start","index":1,"content_block":{"type":"tool_use","id":"call","name":"lookup","input":{}}}`,
				`{"type":"content_block_delta","index":1,"delta":{"type":"input_json_delta","partial_json":"{}"}}`,
				`{"type":"content_block_stop","index":1}`,
				`{"type":"message_delta","delta":{"stop_reason":"tool_use"},"usage":{"output_tokens":2}}`, `{"type":"message_stop"}`), "/messages", "X-Api-Key"},
		{"gemini", gemini.New,
			`{"responseId":"fixture","candidates":[{"index":0,"content":{"parts":[{"text":"Tiếng Việt"},{"functionCall":{"id":"call","name":"lookup","args":{}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":2}}`,
			frames(`{"responseId":"fixture","candidates":[{"index":0,"content":{"parts":[{"text":"Tiếng Việt"},{"functionCall":{"id":"call","name":"lookup","args":{}}}]},"finishReason":"STOP"}],"usageMetadata":{"promptTokenCount":0,"candidatesTokenCount":2}}`), "/models/m:generateContent", "X-Goog-Api-Key"},
	}
	for _, dialect := range []compatible.Protocol{compatible.VLLM, compatible.SGLang, compatible.Ollama, compatible.OpenAICompatible} {
		tests = append(tests, struct {
			name                         string
			newClient                    constructor
			response, stream, path, auth string
		}{string(dialect), func(c provider.Config) (*provider.Client, error) { return compatible.New(c, dialect) }, openAIResponse, openAIStream, "/chat/completions", "Authorization"})
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var calls atomic.Int32
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				ordinal := calls.Add(1)
				defer r.Body.Close()
				data, err := io.ReadAll(r.Body)
				if err != nil {
					t.Error(err)
					return
				}
				for _, want := range []string{"question", "lookup", "image.png"} {
					if !strings.Contains(string(data), want) {
						t.Errorf("wire dropped %s: %s", want, data)
					}
				}
				path := tc.path
				if ordinal == 2 {
					path = strings.ReplaceAll(path, ":generateContent", ":streamGenerateContent")
				}
				if r.URL.Path != path || r.Header.Get(tc.auth) == "" {
					t.Errorf("incorrect endpoint/auth: %s", r.URL.Path)
				}
				if tc.name == "gemini" && ordinal == 2 && r.URL.Query().Get("alt") != "sse" {
					t.Error("missing SSE query")
				}
				if ordinal == 1 {
					w.Header().Set("Content-Type", "application/json")
					_, _ = io.WriteString(w, tc.response)
				} else {
					w.Header().Set("Content-Type", "text/event-stream")
					_, _ = io.WriteString(w, tc.stream)
				}
			}))
			defer upstream.Close()
			caps := inference.Capabilities{Chat: true, Streaming: true, Tools: true, Images: true, ContextTokens: 128, MaxOutputTokens: 16}
			client, err := tc.newClient(provider.Config{BaseURL: upstream.URL, APIKey: "fixture-only", Target: inference.Target{Identity: inference.Identity{ProviderID: tc.name, ModelID: "m", Version: "v", EndpointID: "e"}, ModelCapabilities: caps, EndpointCapabilities: caps}, AllowLoopbackHTTP: true, Timeout: 2 * time.Second, MaxResponseBytes: 1 << 20})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			req := inference.ChatRequest{RequestID: "r", Model: "m", Deadline: time.Now().Add(5 * time.Second), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "question"}, {Type: "image", URL: "https://example.invalid/image.png", MIME: "image/png"}}}}, Tools: []inference.ToolDefinition{{Name: "lookup", Parameters: json.RawMessage(`{"type":"object"}`)}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 8}}
			out, err := client.Complete(context.Background(), req, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(out.Choices) != 1 || out.Choices[0].FinishReason != inference.FinishTools || len(out.Choices[0].Message.ToolCalls) != 1 || out.Usage.InputTokens == nil || *out.Usage.InputTokens != 0 || out.Usage.OutputTokens == nil || *out.Usage.OutputTokens != 2 {
				t.Fatalf("rich normalization: %+v", out)
			}
			req.Stream = true
			var text, arguments string
			var usage inference.Usage
			finish, terminal := 0, 0
			err = client.Stream(context.Background(), req, 1, func(event inference.StreamEvent) error {
				switch event.Kind {
				case inference.ContentDelta:
					text += event.Content.Text
				case inference.ToolDelta:
					arguments += event.Tool.Arguments
				case inference.UsageEvent:
					usage = *event.Usage
				case inference.Finish:
					if event.FinishReason != inference.FinishTools {
						t.Error("tool finish lost")
					}
					finish++
				case inference.TerminalSuccess:
					terminal++
				}
				return nil
			})
			if err != nil || text != "Tiếng Việt" || arguments != "{}" || finish != 1 || terminal != 1 || usage.InputTokens == nil || *usage.InputTokens != 0 || usage.OutputTokens == nil || *usage.OutputTokens != 2 {
				t.Fatalf("rich stream: err=%v text=%q args=%q finish=%d terminal=%d usage=%+v", err, text, arguments, finish, terminal, usage)
			}
			if calls.Load() != 2 {
				t.Fatalf("unexpected calls=%d", calls.Load())
			}
		})
	}
}
