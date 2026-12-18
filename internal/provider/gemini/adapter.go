// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/gemini/adapter.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Translate canonical requests and normalize responses, errors and usage for Gemini content parts, generation and streaming response formats.
//
// Boundaries / invariants:
// Exactly one adapter attempt; no hidden retries, fallback, unauthorized redirects or silent unsupported fields.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Use gemini HTTP contract fixtures for request mapping, streaming, errors, cancellation and upstream call count.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package gemini

import (
	"encoding/json"
	"fmt"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"net/http"
	"net/url"
	"strings"
)

type Codec struct{}

func New(c provider.Config) (*provider.Client, error) { return provider.New(c, Codec{}) }
func (Codec) Headers(key string) http.Header          { return http.Header{"X-Goog-Api-Key": []string{key}} }
func (Codec) Chat(r inference.ChatRequest) (string, any, error) {
	contents := []any{}
	system := []any{}
	names := map[string]string{}
	for _, m := range r.Messages {
		parts := []any{}
		for _, p := range m.Content {
			switch p.Type {
			case "text":
				parts = append(parts, map[string]any{"text": p.Text})
			case "image", "audio":
				if p.MIME == "" {
					return "", nil, provider.Unsupported()
				}
				if strings.HasPrefix(p.URL, "data:") {
					prefix, data, ok := strings.Cut(p.URL, ",")
					if !ok || prefix != "data:"+p.MIME+";base64" {
						return "", nil, provider.Unsupported()
					}
					parts = append(parts, map[string]any{"inlineData": map[string]any{"mimeType": p.MIME, "data": data}})
				} else {
					parts = append(parts, map[string]any{"fileData": map[string]any{"mimeType": p.MIME, "fileUri": p.URL}})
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
			role = "model"
		}
		for _, t := range m.ToolCalls {
			names[t.ID] = t.Name
			parts = append(parts, map[string]any{"functionCall": map[string]any{"id": t.ID, "name": t.Name, "args": json.RawMessage(t.Arguments)}})
		}
		if m.Role == inference.Tool {
			name, ok := names[m.ToolCallID]
			if !ok || len(m.Content) != 1 || m.Content[0].Type != "text" {
				return "", nil, provider.Unsupported()
			}
			parts = []any{map[string]any{"functionResponse": map[string]any{"id": m.ToolCallID, "name": name, "response": map[string]any{"result": m.Content[0].Text}}}}
		}
		contents = append(contents, map[string]any{"role": role, "parts": parts})
	}
	config := map[string]any{"maxOutputTokens": r.Parameters.MaxOutputTokens}
	if r.Parameters.Temperature != nil {
		config["temperature"] = *r.Parameters.Temperature
	}
	if r.Parameters.TopP != nil {
		config["topP"] = *r.Parameters.TopP
	}
	if len(r.Parameters.Stop) > 0 {
		config["stopSequences"] = r.Parameters.Stop
	}
	if r.Output != nil {
		if r.Output.Strict != nil && !*r.Output.Strict {
			return "", nil, provider.Unsupported()
		}
		config["responseMimeType"] = "application/json"
		if r.Output.Type == "json_schema" {
			config["responseJsonSchema"] = r.Output.Schema
		}
	}
	body := map[string]any{"contents": contents, "generationConfig": config}
	if len(system) > 0 {
		body["systemInstruction"] = map[string]any{"parts": system}
	}
	declarations := []any{}
	for _, t := range r.Tools {
		declarations = append(declarations, map[string]any{"name": t.Name, "description": t.Description, "parametersJsonSchema": t.Parameters})
	}
	if len(declarations) > 0 {
		body["tools"] = []any{map[string]any{"functionDeclarations": declarations}}
	}
	action := "generateContent"
	if r.Stream {
		action = "streamGenerateContent?alt=sse"
	}
	return "models/" + url.PathEscape(r.Model) + ":" + action, body, nil
}

type part struct {
	Text         string `json:"text"`
	FunctionCall *struct {
		ID   string          `json:"id"`
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"functionCall"`
	Thought          bool   `json:"thought"`
	ThoughtSignature string `json:"thoughtSignature"`
}
type response struct {
	ID         string `json:"responseId"`
	Candidates []struct {
		Index   int `json:"index"`
		Content struct {
			Parts []part `json:"parts"`
		} `json:"content"`
		FinishReason string `json:"finishReason"`
	} `json:"candidates"`
	Usage json.RawMessage `json:"usageMetadata"`
}

func usage(raw json.RawMessage) (inference.Usage, error) {
	return provider.Usage(raw, "promptTokenCount", "candidatesTokenCount", "cachedContentTokenCount", "thoughtsTokenCount")
}
func (Codec) Response(b []byte) (inference.ChatResponse, error) {
	var w response
	out := inference.ChatResponse{}
	if json.Unmarshal(b, &w) != nil {
		return out, provider.Unsupported()
	}
	out.ID = w.ID
	out.UpstreamID = w.ID
	for _, c := range w.Candidates {
		m := inference.Message{Role: inference.Assistant}
		for i, p := range c.Content.Parts {
			if p.Thought || p.ThoughtSignature != "" {
				return out, provider.Unsupported()
			}
			if p.Text != "" {
				m.Content = append(m.Content, inference.Content{Type: "text", Text: p.Text})
			}
			if f := p.FunctionCall; f != nil {
				if f.Name == "" || !json.Valid(f.Args) {
					return out, provider.Unsupported()
				}
				id := f.ID
				if id == "" {
					id = fmt.Sprintf("call_%d_%d", c.Index, i)
				}
				m.ToolCalls = append(m.ToolCalls, inference.ToolCall{ID: id, Name: f.Name, Arguments: string(f.Args)})
			}
		}
		f, e := provider.Finish(c.FinishReason)
		if e != nil {
			return out, e
		}
		if len(m.ToolCalls) > 0 && f == inference.FinishStop {
			f = inference.FinishTools
		}
		out.Choices = append(out.Choices, inference.Choice{Index: c.Index, Message: m, FinishReason: f})
	}
	u, e := usage(w.Usage)
	out.Usage = u
	return out, e
}

// Gemini has no [DONE] marker. EOF is successful only after every candidate finishes.
type events struct {
	finished  map[int]bool
	toolIndex map[int]int
}

func (Codec) Events() provider.EventDecoder {
	return &events{finished: map[int]bool{}, toolIndex: map[int]int{}}
}
func (e *events) Decode(_ string, b []byte) ([]inference.StreamEvent, bool, error) {
	if len(b) == 0 {
		if len(e.finished) == 0 {
			return nil, false, provider.Unsupported()
		}
		for _, f := range e.finished {
			if !f {
				return nil, false, provider.Unsupported()
			}
		}
		return nil, true, nil
	}
	var w response
	if json.Unmarshal(b, &w) != nil {
		return nil, false, provider.Unsupported()
	}
	out := []inference.StreamEvent{}
	for _, c := range w.Candidates {
		if e.finished[c.Index] {
			return nil, false, provider.Unsupported()
		}
		e.finished[c.Index] = false
		for _, p := range c.Content.Parts {
			if p.Thought || p.ThoughtSignature != "" {
				return nil, false, provider.Unsupported()
			}
			if p.Text != "" {
				out = append(out, inference.StreamEvent{Kind: inference.ContentDelta, ChoiceIndex: c.Index, Content: &inference.Content{Type: "text", Text: p.Text}})
			}
			if f := p.FunctionCall; f != nil {
				i := e.toolIndex[c.Index]
				e.toolIndex[c.Index]++
				id := f.ID
				if id == "" {
					id = fmt.Sprintf("call_%d_%d", c.Index, i)
				}
				out = append(out, inference.StreamEvent{Kind: inference.ToolDelta, ChoiceIndex: c.Index, Tool: &inference.ToolCallDelta{Index: i, ID: id, Name: f.Name, Arguments: string(f.Args)}})
			}
		}
		if c.FinishReason != "" {
			f, err := provider.Finish(c.FinishReason)
			if err != nil {
				return nil, false, err
			}
			if e.toolIndex[c.Index] > 0 && f == inference.FinishStop {
				f = inference.FinishTools
			}
			e.finished[c.Index] = true
			out = append(out, inference.StreamEvent{Kind: inference.Finish, ChoiceIndex: c.Index, FinishReason: f})
		}
	}
	if len(w.Usage) > 0 {
		u, err := usage(w.Usage)
		if err != nil {
			return nil, false, err
		}
		out = append(out, inference.StreamEvent{Kind: inference.UsageEvent, Usage: &u})
	}
	return out, false, nil
}
func (Codec) Embedding(r inference.EmbeddingRequest) (string, any, error) {
	requests := []any{}
	for _, s := range r.Input {
		b := map[string]any{"model": "models/" + r.Model, "content": map[string]any{"parts": []any{map[string]any{"text": s}}}}
		if r.Dimensions != nil {
			b["outputDimensionality"] = *r.Dimensions
		}
		requests = append(requests, b)
	}
	return "models/" + url.PathEscape(r.Model) + ":batchEmbedContents", map[string]any{"requests": requests}, nil
}
func (Codec) EmbeddingResponse(b []byte) (inference.EmbeddingResponse, error) {
	var w struct {
		Embeddings []struct {
			Values []float64 `json:"values"`
		} `json:"embeddings"`
	}
	out := inference.EmbeddingResponse{}
	if json.Unmarshal(b, &w) != nil {
		return out, provider.Unsupported()
	}
	for i, v := range w.Embeddings {
		out.Data = append(out.Data, inference.Embedding{Index: i, Vector: v.Values})
	}
	return out, nil
}
