// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/anthropic/adapter.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Translate canonical requests and normalize responses, errors and usage for Anthropic messages, content blocks and streaming event formats.
//
// Boundaries / invariants:
// Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Use anthropic HTTP contract fixtures for request mapping, streaming, errors, cancellation and upstream call count.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package anthropic

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"net/http"
)

type Codec struct{}

func New(c provider.Config) (*provider.Client, error) { return provider.New(c, Codec{}) }
func (Codec) Headers(key string) http.Header {
	return http.Header{"X-Api-Key": []string{key}, "Anthropic-Version": []string{"2023-06-01"}}
}
func (Codec) Chat(r inference.ChatRequest) (string, any, error) {
	system := []any{}
	messages := []any{}
	for _, m := range r.Messages {
		parts := []any{}
		for _, p := range m.Content {
			switch p.Type {
			case "text":
				parts = append(parts, map[string]any{"type": "text", "text": p.Text})
			case "image":
				if len(p.URL) > 5 && p.URL[:5] == "https" {
					parts = append(parts, map[string]any{"type": "image", "source": map[string]any{"type": "url", "url": p.URL}})
				} else {
					return "", nil, provider.Unsupported()
				}
			default:
				return "", nil, provider.Unsupported()
			}
		}
		if m.Role == inference.System {
			system = append(system, parts...)
			continue
		}
		if m.Role == inference.Developer {
			return "", nil, provider.Unsupported()
		}
		role := "user"
		if m.Role == inference.Assistant {
			role = "assistant"
		}
		if m.Role == inference.Tool {
			parts = []any{map[string]any{"type": "tool_result", "tool_use_id": m.ToolCallID, "content": parts}}
		}
		for _, t := range m.ToolCalls {
			parts = append(parts, map[string]any{"type": "tool_use", "id": t.ID, "name": t.Name, "input": json.RawMessage(t.Arguments)})
		}
		messages = append(messages, map[string]any{"role": role, "content": parts})
	}
	b := map[string]any{"model": r.Model, "messages": messages, "max_tokens": r.Parameters.MaxOutputTokens, "stream": r.Stream}
	if len(system) > 0 {
		b["system"] = system
	}
	if r.Parameters.Temperature != nil {
		if *r.Parameters.Temperature > 1 {
			return "", nil, provider.Unsupported()
		}
		b["temperature"] = *r.Parameters.Temperature
	}
	if r.Parameters.TopP != nil {
		b["top_p"] = *r.Parameters.TopP
	}
	if len(r.Parameters.Stop) > 0 {
		b["stop_sequences"] = r.Parameters.Stop
	}
	tools := []any{}
	for _, t := range r.Tools {
		tools = append(tools, map[string]any{"name": t.Name, "description": t.Description, "input_schema": t.Parameters})
	}
	if len(tools) > 0 {
		b["tools"] = tools
	}
	if r.Output != nil {
		if r.Output.Strict != nil && !*r.Output.Strict {
			return "", nil, provider.Unsupported()
		}
		if r.Output.Type != "json_schema" {
			return "", nil, provider.Unsupported()
		}
		b["output_config"] = map[string]any{"format": map[string]any{"type": "json_schema", "schema": r.Output.Schema}}
	}
	return "messages", b, nil
}

type block struct {
	Type        string          `json:"type"`
	Text        string          `json:"text"`
	ID          string          `json:"id"`
	Name        string          `json:"name"`
	Input       json.RawMessage `json:"input"`
	PartialJSON string          `json:"partial_json"`
}
type message struct {
	ID         string          `json:"id"`
	Role       string          `json:"role"`
	Content    []block         `json:"content"`
	StopReason string          `json:"stop_reason"`
	Usage      json.RawMessage `json:"usage"`
}

func usage(raw json.RawMessage) (inference.Usage, error) {
	return provider.Usage(raw, "input_tokens", "output_tokens", "cache_read_input_tokens", "")
}
func (Codec) Response(b []byte) (inference.ChatResponse, error) {
	var w message
	out := inference.ChatResponse{}
	if json.Unmarshal(b, &w) != nil || w.ID == "" || w.Role != "assistant" {
		return out, provider.Unsupported()
	}
	m := inference.Message{Role: inference.Assistant}
	for _, p := range w.Content {
		switch p.Type {
		case "text":
			m.Content = append(m.Content, inference.Content{Type: "text", Text: p.Text})
		case "tool_use":
			if p.ID == "" || p.Name == "" || !json.Valid(p.Input) {
				return out, provider.Unsupported()
			}
			m.ToolCalls = append(m.ToolCalls, inference.ToolCall{ID: p.ID, Name: p.Name, Arguments: string(p.Input)})
		default:
			return out, provider.Unsupported()
		}
	}
	f, e := provider.Finish(w.StopReason)
	if e != nil {
		return out, e
	}
	out.ID = w.ID
	out.UpstreamID = w.ID
	out.Choices = []inference.Choice{{Message: m, FinishReason: f}}
	out.Usage, e = usage(w.Usage)
	return out, e
}
func (Codec) Embedding(inference.EmbeddingRequest) (string, any, error) {
	return "", nil, provider.Unsupported()
}
func (Codec) EmbeddingResponse([]byte) (inference.EmbeddingResponse, error) {
	return inference.EmbeddingResponse{}, provider.Unsupported()
}

type events struct {
	started  bool
	finished bool
	usage    inference.Usage
	tools    map[int]int
	nextTool int
}

func (Codec) Events() provider.EventDecoder { return &events{tools: map[int]int{}} }
func (e *events) Decode(_ string, b []byte) ([]inference.StreamEvent, bool, error) {
	var w struct {
		Type         string  `json:"type"`
		Index        int     `json:"index"`
		Message      message `json:"message"`
		ContentBlock block   `json:"content_block"`
		Delta        struct {
			Type        string `json:"type"`
			Text        string `json:"text"`
			PartialJSON string `json:"partial_json"`
			StopReason  string `json:"stop_reason"`
		} `json:"delta"`
		Usage json.RawMessage `json:"usage"`
	}
	if json.Unmarshal(b, &w) != nil {
		return nil, false, provider.Unsupported()
	}
	if w.Type != "ping" && w.Type != "message_start" && !e.started ||
		e.finished && w.Type != "ping" && w.Type != "message_stop" {
		return nil, false, provider.Unsupported()
	}
	out := []inference.StreamEvent{}
	switch w.Type {
	case "ping", "content_block_stop":
	case "message_start":
		if e.started {
			return nil, false, provider.Unsupported()
		}
		e.started = true
		u, err := usage(w.Message.Usage)
		if err != nil {
			return nil, false, err
		}
		e.usage = u
		if len(w.Message.Usage) > 0 {
			out = append(out, inference.StreamEvent{Kind: inference.UsageEvent, Usage: &u})
		}
	case "content_block_start":
		if !e.started {
			return nil, false, provider.Unsupported()
		}
		switch w.ContentBlock.Type {
		case "tool_use":
			i := e.nextTool
			e.nextTool++
			e.tools[w.Index] = i
			out = append(out, inference.StreamEvent{Kind: inference.ToolDelta, Tool: &inference.ToolCallDelta{Index: i, ID: w.ContentBlock.ID, Name: w.ContentBlock.Name}})
		case "text":
			if w.ContentBlock.Text != "" {
				out = append(out, inference.StreamEvent{Kind: inference.ContentDelta, Content: &inference.Content{Type: "text", Text: w.ContentBlock.Text}})
			}
		default:
			return nil, false, provider.Unsupported()
		}
	case "content_block_delta":
		switch w.Delta.Type {
		case "text_delta":
			out = append(out, inference.StreamEvent{Kind: inference.ContentDelta, Content: &inference.Content{Type: "text", Text: w.Delta.Text}})
		case "input_json_delta":
			i, ok := e.tools[w.Index]
			if !ok {
				return nil, false, provider.Unsupported()
			}
			out = append(out, inference.StreamEvent{Kind: inference.ToolDelta, Tool: &inference.ToolCallDelta{Index: i, Arguments: w.Delta.PartialJSON}})
		default:
			return nil, false, provider.Unsupported()
		}
	case "message_delta":
		if w.Delta.StopReason != "" {
			f, err := provider.Finish(w.Delta.StopReason)
			if err != nil {
				return nil, false, err
			}
			e.finished = true
			out = append(out, inference.StreamEvent{Kind: inference.Finish, FinishReason: f})
		}
		if len(w.Usage) > 0 && string(w.Usage) != "null" {
			u, err := usage(w.Usage)
			if err != nil {
				return nil, false, err
			}
			if u.InputTokens == nil {
				u.InputTokens = e.usage.InputTokens
			}
			if u.CacheTokens == nil {
				u.CacheTokens = e.usage.CacheTokens
			}
			if u.ProviderCounters == nil {
				u.ProviderCounters = map[string]int64{}
			}
			for k, v := range e.usage.ProviderCounters {
				if _, ok := u.ProviderCounters[k]; !ok {
					u.ProviderCounters[k] = v
				}
			}
			e.usage = u
			out = append(out, inference.StreamEvent{Kind: inference.UsageEvent, Usage: &u})
		}
	case "message_stop":
		if !e.started || !e.finished {
			return nil, false, provider.Unsupported()
		}
		return out, true, nil
	default:
		return nil, false, provider.Unsupported()
	}
	return out, false, nil
}
