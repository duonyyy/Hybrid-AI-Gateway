// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/openai/adapter.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Translate canonical requests and normalize responses, errors and usage for OpenAI chat, streaming and supported embedding wire formats.
//
// Boundaries / invariants:
// Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Use openai HTTP contract fixtures for request mapping, streaming, errors, cancellation and upstream call count.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package openai

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"net/http"
)

type Codec struct{}

func New(c provider.Config) (*provider.Client, error) { return provider.New(c, Codec{}) }
func (Codec) Headers(key string) http.Header {
	h := make(http.Header)
	if key != "" {
		h.Set("Authorization", "Bearer "+key)
	}
	return h
}
func (Codec) Chat(r inference.ChatRequest) (string, any, error) {
	messages := make([]any, 0, len(r.Messages))
	for _, m := range r.Messages {
		parts := make([]any, 0, len(m.Content))
		for _, p := range m.Content {
			switch p.Type {
			case "text":
				parts = append(parts, map[string]any{"type": "text", "text": p.Text})
			case "image":
				parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": p.URL}})
			default:
				return "", nil, provider.Unsupported()
			}
		}
		out := map[string]any{"role": m.Role, "content": parts}
		if m.Role == inference.Tool {
			if len(m.Content) != 1 || m.Content[0].Type != "text" {
				return "", nil, provider.Unsupported()
			}
			out["content"] = m.Content[0].Text
			out["tool_call_id"] = m.ToolCallID
		}
		calls := []any{}
		for _, t := range m.ToolCalls {
			calls = append(calls, map[string]any{"id": t.ID, "type": "function", "function": map[string]any{"name": t.Name, "arguments": t.Arguments}})
		}
		if len(calls) > 0 {
			out["tool_calls"] = calls
		}
		messages = append(messages, out)
	}
	body := map[string]any{"model": r.Model, "messages": messages, "stream": r.Stream, "max_completion_tokens": r.Parameters.MaxOutputTokens}
	if r.Stream {
		body["stream_options"] = map[string]any{"include_usage": true}
	}
	if r.Parameters.Temperature != nil {
		body["temperature"] = *r.Parameters.Temperature
	}
	if r.Parameters.TopP != nil {
		body["top_p"] = *r.Parameters.TopP
	}
	if len(r.Parameters.Stop) > 0 {
		body["stop"] = r.Parameters.Stop
	}
	tools := []any{}
	for _, t := range r.Tools {
		tools = append(tools, map[string]any{"type": "function", "function": map[string]any{"name": t.Name, "description": t.Description, "parameters": t.Parameters}})
	}
	if len(tools) > 0 {
		body["tools"] = tools
	}
	if r.Output != nil {
		f := map[string]any{"type": r.Output.Type}
		if r.Output.Type == "json_schema" {
			name := r.Output.Name
			if name == "" {
				name = "response"
			}
			strict := true
			if r.Output.Strict != nil {
				strict = *r.Output.Strict
			}
			f["json_schema"] = map[string]any{"name": name, "schema": r.Output.Schema, "strict": strict}
		}
		body["response_format"] = f
	}
	return "chat/completions", body, nil
}

type wireMessage struct {
	Role      string  `json:"role"`
	Content   *string `json:"content"`
	Refusal   *string `json:"refusal"`
	ToolCalls []struct {
		Index    int    `json:"index"`
		ID       string `json:"id"`
		Type     string `json:"type"`
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}
type response struct {
	ID      string `json:"id"`
	Choices []struct {
		Index        int         `json:"index"`
		Message      wireMessage `json:"message"`
		Delta        wireMessage `json:"delta"`
		FinishReason *string     `json:"finish_reason"`
	} `json:"choices"`
	Usage json.RawMessage `json:"usage"`
	Error json.RawMessage `json:"error"`
}

func usage(raw json.RawMessage) (inference.Usage, error) {
	return provider.Usage(raw, "prompt_tokens", "completion_tokens", "prompt_tokens_details.cached_tokens", "completion_tokens_details.reasoning_tokens")
}
func (Codec) Response(b []byte) (inference.ChatResponse, error) {
	var w response
	out := inference.ChatResponse{}
	if json.Unmarshal(b, &w) != nil || w.ID == "" || len(w.Error) > 0 {
		return out, provider.Unsupported()
	}
	out.ID = w.ID
	out.UpstreamID = w.ID
	for _, c := range w.Choices {
		if c.FinishReason == nil || c.Message.Role != "assistant" || c.Index < 0 {
			return out, provider.Unsupported()
		}
		finish, e := provider.Finish(*c.FinishReason)
		if e != nil {
			return out, e
		}
		m := inference.Message{Role: inference.Assistant}
		if c.Message.Content != nil {
			m.Content = append(m.Content, inference.Content{Type: "text", Text: *c.Message.Content})
		}
		if c.Message.Refusal != nil {
			m.Content = append(m.Content, inference.Content{Type: "text", Text: *c.Message.Refusal})
		}
		for _, t := range c.Message.ToolCalls {
			if t.Type != "function" || t.ID == "" || t.Function.Name == "" || !json.Valid([]byte(t.Function.Arguments)) {
				return out, provider.Unsupported()
			}
			m.ToolCalls = append(m.ToolCalls, inference.ToolCall{ID: t.ID, Name: t.Function.Name, Arguments: t.Function.Arguments})
		}
		out.Choices = append(out.Choices, inference.Choice{Index: c.Index, Message: m, FinishReason: finish})
	}
	var e error
	out.Usage, e = usage(w.Usage)
	return out, e
}
func (Codec) Events() provider.EventDecoder { return &events{finished: map[int]bool{}} }

type events struct {
	finished map[int]bool
	seen     bool
}

func (e *events) Decode(_ string, b []byte) ([]inference.StreamEvent, bool, error) {
	if string(b) == "[DONE]" {
		if !e.seen {
			return nil, false, provider.Unsupported()
		}
		for _, done := range e.finished {
			if !done {
				return nil, false, provider.Unsupported()
			}
		}
		return nil, true, nil
	}
	var w response
	if json.Unmarshal(b, &w) != nil || len(w.Error) > 0 {
		return nil, false, provider.Unsupported()
	}
	out := []inference.StreamEvent{}
	for _, c := range w.Choices {
		if e.finished[c.Index] {
			return nil, false, provider.Unsupported()
		}
		e.seen = true
		e.finished[c.Index] = false
		if c.Delta.Content != nil {
			out = append(out, inference.StreamEvent{Kind: inference.ContentDelta, ChoiceIndex: c.Index, Content: &inference.Content{Type: "text", Text: *c.Delta.Content}})
		}
		if c.Delta.Refusal != nil {
			out = append(out, inference.StreamEvent{Kind: inference.ContentDelta, ChoiceIndex: c.Index, Content: &inference.Content{Type: "text", Text: *c.Delta.Refusal}})
		}
		for _, t := range c.Delta.ToolCalls {
			out = append(out, inference.StreamEvent{Kind: inference.ToolDelta, ChoiceIndex: c.Index, Tool: &inference.ToolCallDelta{Index: t.Index, ID: t.ID, Name: t.Function.Name, Arguments: t.Function.Arguments}})
		}
		if c.FinishReason != nil {
			f, err := provider.Finish(*c.FinishReason)
			if err != nil {
				return nil, false, err
			}
			e.finished[c.Index] = true
			out = append(out, inference.StreamEvent{Kind: inference.Finish, ChoiceIndex: c.Index, FinishReason: f})
		}
	}
	if len(w.Usage) > 0 && string(w.Usage) != "null" {
		u, err := usage(w.Usage)
		if err != nil {
			return nil, false, err
		}
		out = append(out, inference.StreamEvent{Kind: inference.UsageEvent, Usage: &u})
	}
	return out, false, nil
}
func (Codec) Embedding(r inference.EmbeddingRequest) (string, any, error) {
	b := map[string]any{"model": r.Model, "input": r.Input, "encoding_format": "float"}
	if r.Dimensions != nil {
		b["dimensions"] = *r.Dimensions
	}
	return "embeddings", b, nil
}
func (Codec) EmbeddingResponse(b []byte) (inference.EmbeddingResponse, error) {
	var w struct {
		Data []struct {
			Index  int       `json:"index"`
			Vector []float64 `json:"embedding"`
		} `json:"data"`
		Usage json.RawMessage `json:"usage"`
	}
	if json.Unmarshal(b, &w) != nil {
		return inference.EmbeddingResponse{}, provider.Unsupported()
	}
	u, e := provider.Usage(w.Usage, "prompt_tokens", "", "", "")
	out := inference.EmbeddingResponse{Usage: u}
	for _, v := range w.Data {
		out.Data = append(out.Data, inference.Embedding{Index: v.Index, Vector: v.Vector})
	}
	return out, e
}
