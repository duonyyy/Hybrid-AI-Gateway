// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/handler.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Translate OpenAI-compatible HTTP requests and write normalized responses or SSE.
//
// Boundaries / invariants:
// Delegate execution; never expose production before activation or retry postcommit.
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

package inference

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"time"
	"unicode/utf8"

	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/streaming"
)

type HTTPOptions struct {
	MaxRequestBytes     int64
	MaxResponseBytes    int
	MaxFrameBytes       int
	RequestTimeout      time.Duration
	IdleTimeout         time.Duration
	WriteTimeout        time.Duration
	DefaultOutputTokens int64
}

func DefaultHTTPOptions() HTTPOptions {
	return HTTPOptions{MaxRequestBytes: 1 << 20, MaxResponseBytes: 8 << 20,
		MaxFrameBytes: 1 << 20, RequestTimeout: 60 * time.Second,
		IdleTimeout: 15 * time.Second, WriteTimeout: 5 * time.Second, DefaultOutputTokens: 256}
}

type Handler struct {
	service *Service
	options HTTPOptions
}

func NewHandler(service *Service, options HTTPOptions) (*Handler, error) {
	if options.MaxRequestBytes <= 0 || options.MaxRequestBytes > 16<<20 ||
		options.MaxResponseBytes <= 0 || options.MaxResponseBytes > 16<<20 ||
		options.MaxFrameBytes <= 0 || options.MaxFrameBytes > 16<<20 ||
		options.RequestTimeout <= 0 || options.IdleTimeout <= 0 ||
		options.WriteTimeout <= 0 || options.DefaultOutputTokens <= 0 {
		return nil, errors.New("invalid inference HTTP limits")
	}
	return &Handler{service: service, options: options}, nil
}

type wireFunction struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
	Arguments   string          `json:"arguments,omitempty"`
}
type wireTool struct {
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}
type wireCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}
type wireMessage struct {
	Role       Role            `json:"role"`
	Content    json.RawMessage `json:"content"`
	ToolCallID string          `json:"tool_call_id,omitempty"`
	ToolCalls  []wireCall      `json:"tool_calls,omitempty"`
}
type wireChat struct {
	Model         string        `json:"model"`
	Messages      []wireMessage `json:"messages"`
	Tools         []wireTool    `json:"tools,omitempty"`
	Stream        bool          `json:"stream,omitempty"`
	StreamOptions *struct {
		IncludeUsage bool `json:"include_usage"`
	} `json:"stream_options,omitempty"`
	MaxTokens           *int64          `json:"max_tokens,omitempty"`
	MaxCompletionTokens *int64          `json:"max_completion_tokens,omitempty"`
	Temperature         *float64        `json:"temperature,omitempty"`
	TopP                *float64        `json:"top_p,omitempty"`
	Stop                json.RawMessage `json:"stop,omitempty"`
	N                   *int            `json:"n,omitempty"`
	ResponseFormat      *struct {
		Type       string `json:"type"`
		JSONSchema *struct {
			Name   string          `json:"name"`
			Schema json.RawMessage `json:"schema"`
			Strict *bool           `json:"strict,omitempty"`
		} `json:"json_schema,omitempty"`
	} `json:"response_format,omitempty"`
}

type wireEmbedding struct {
	Model          string          `json:"model"`
	Input          json.RawMessage `json:"input"`
	Dimensions     *int            `json:"dimensions,omitempty"`
	EncodingFormat string          `json:"encoding_format,omitempty"`
}

func strictJSON(data []byte, target any) error {
	if Decode(bytes.NewReader(data), target) != nil {
		return apiFailure("invalid_request", 400)
	}
	return nil
}

func decodeParts(raw json.RawMessage) ([]Content, error) {
	if len(raw) == 0 || bytes.Equal(raw, []byte("null")) {
		return nil, nil
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return []Content{{Type: "text", Text: text}}, nil
	}
	var parts []struct {
		Type  string  `json:"type"`
		Text  *string `json:"text,omitempty"`
		Image *struct {
			URL string `json:"url"`
		} `json:"image_url,omitempty"`
	}
	if strictJSON(raw, &parts) != nil {
		return nil, apiFailure("invalid_content", 400)
	}
	result := make([]Content, 0, len(parts))
	for _, part := range parts {
		switch part.Type {
		case "text":
			if part.Text == nil || part.Image != nil {
				return nil, apiFailure("invalid_content", 400)
			}
			result = append(result, Content{Type: "text", Text: *part.Text})
		case "image_url":
			if part.Image == nil || part.Text != nil {
				return nil, apiFailure("invalid_content", 400)
			}
			result = append(result, Content{Type: "image", URL: part.Image.URL})
		default:
			return nil, apiFailure("unsupported_content", 400)
		}
	}
	return result, nil
}

func (w wireChat) canonical(id string, deadline time.Time, defaultTokens int64) (ChatRequest, error) {
	r := ChatRequest{RequestID: id, Model: w.Model, Deadline: deadline, Stream: w.Stream,
		Parameters: GenerationParameters{MaxOutputTokens: defaultTokens, Temperature: w.Temperature, TopP: w.TopP}}
	if w.N != nil && *w.N != 1 || w.StreamOptions != nil && !w.Stream ||
		w.MaxTokens != nil && w.MaxCompletionTokens != nil {
		return r, apiFailure("unsupported_parameter", 400)
	}
	if w.MaxTokens != nil {
		r.Parameters.MaxOutputTokens = *w.MaxTokens
	}
	if w.MaxCompletionTokens != nil {
		r.Parameters.MaxOutputTokens = *w.MaxCompletionTokens
	}
	if len(w.Stop) > 0 {
		var one string
		if json.Unmarshal(w.Stop, &one) == nil {
			r.Parameters.Stop = []string{one}
		} else {
			if json.Unmarshal(w.Stop, &r.Parameters.Stop) != nil || bytes.Equal(w.Stop, []byte("null")) {
				return r, apiFailure("invalid_stop", 400)
			}
		}
		if len(r.Parameters.Stop) == 0 || len(r.Parameters.Stop) > 4 {
			return r, apiFailure("invalid_stop", 400)
		}
	}
	for _, m := range w.Messages {
		parts, err := decodeParts(m.Content)
		if err != nil {
			return r, err
		}
		message := Message{Role: m.Role, Content: parts, ToolCallID: m.ToolCallID}
		for _, call := range m.ToolCalls {
			if call.Type != "function" || call.Function.Description != "" || len(call.Function.Parameters) != 0 {
				return r, apiFailure("unsupported_tool_call", 400)
			}
			message.ToolCalls = append(message.ToolCalls, ToolCall{ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments})
		}
		r.Messages = append(r.Messages, message)
	}
	for _, tool := range w.Tools {
		if tool.Type != "function" || tool.Function.Arguments != "" {
			return r, apiFailure("unsupported_tool", 400)
		}
		r.Tools = append(r.Tools, ToolDefinition{Name: tool.Function.Name, Description: tool.Function.Description, Parameters: tool.Function.Parameters})
	}
	if w.ResponseFormat != nil {
		format := w.ResponseFormat
		switch format.Type {
		case "text":
			if format.JSONSchema != nil {
				return r, apiFailure("invalid_response_format", 400)
			}
		case "json_object":
			if format.JSONSchema != nil {
				return r, apiFailure("invalid_response_format", 400)
			}
			r.Output = &StructuredOutput{Type: format.Type}
		case "json_schema":
			schema := format.JSONSchema
			if schema == nil || schema.Name == "" {
				return r, apiFailure("unsupported_response_format", 400)
			}
			r.Output = &StructuredOutput{Type: format.Type, Schema: schema.Schema, Name: schema.Name, Strict: schema.Strict}
		default:
			return r, apiFailure("unsupported_response_format", 400)
		}
	}
	return r, nil
}

func (h *Handler) ServeHTTP(response http.ResponseWriter, request *http.Request) {
	writer := &streaming.Writer{ResponseWriter: response}
	if request.URL.Path != "/v1/chat/completions" && request.URL.Path != "/v1/embeddings" {
		http.NotFound(writer, request)
		return
	}
	id := httpserver.RequestIDFromContext(request.Context())
	if id == "" {
		idBytes := make([]byte, 16)
		if _, err := rand.Read(idBytes); err != nil {
			h.writeError(writer, "", apiFailure("internal_error", 500))
			return
		}
		id = "chatcmpl-" + hex.EncodeToString(idBytes)
	}
	writer.Header().Set("X-Request-ID", id)
	if !h.service.enabled() {
		h.writeError(writer, id, apiFailure("inference_disabled", 503))
		return
	}
	if request.Method != http.MethodPost {
		writer.Header().Set("Allow", http.MethodPost)
		h.writeError(writer, id, apiFailure("method_not_allowed", 405))
		return
	}
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		h.writeError(writer, id, apiFailure("unsupported_media_type", 415))
		return
	}
	ctx, cancel := context.WithTimeout(request.Context(), h.options.RequestTimeout)
	defer cancel()
	controller := http.NewResponseController(writer)
	// Refuse fixture dispatch if this transport cannot enforce downstream bounds.
	if err := controller.SetReadDeadline(time.Now().Add(h.options.RequestTimeout)); err != nil {
		h.writeError(writer, id, apiFailure("unsupported_http_transport", 503))
		return
	}
	defer controller.SetReadDeadline(time.Time{})
	defer controller.SetWriteDeadline(time.Time{})
	request.Body = http.MaxBytesReader(writer, request.Body, h.options.MaxRequestBytes)
	defer request.Body.Close()
	data, err := io.ReadAll(request.Body)
	if err != nil {
		var tooLarge *http.MaxBytesError
		status := 400
		if errors.As(err, &tooLarge) {
			status = 413
		}
		h.writeError(writer, id, apiFailure("invalid_request_body", status))
		return
	}
	deadline, _ := ctx.Deadline()
	if request.URL.Path == "/v1/embeddings" {
		h.embeddings(ctx, writer, data, id)
		return
	}
	var wire wireChat
	if strictJSON(data, &wire) != nil {
		h.writeError(writer, id, apiFailure("invalid_request", 400))
		return
	}
	canonical, err := wire.canonical(id, deadline, h.options.DefaultOutputTokens)
	if err != nil {
		h.writeError(writer, id, err)
		return
	}
	if wire.Stream {
		includeUsage := wire.StreamOptions != nil && wire.StreamOptions.IncludeUsage
		h.stream(ctx, writer, canonical, includeUsage)
		return
	}
	result, err := h.service.Complete(ctx, canonical)
	if err != nil {
		h.writeError(writer, id, err)
		return
	}
	choices := make([]any, 0, len(result.Choices))
	for _, choice := range result.Choices {
		message := map[string]any{"role": "assistant", "content": nil}
		var content string
		for _, part := range choice.Message.Content {
			if part.Type != "text" {
				h.writeError(writer, id, apiFailure("invalid_upstream_response", 502))
				return
			}
			content += part.Text
		}
		if len(choice.Message.Content) > 0 {
			message["content"] = content
		}
		calls := make([]any, 0, len(choice.Message.ToolCalls))
		for _, call := range choice.Message.ToolCalls {
			calls = append(calls, map[string]any{"id": call.ID, "type": "function", "function": map[string]any{"name": call.Name, "arguments": call.Arguments}})
		}
		if len(calls) > 0 {
			message["tool_calls"] = calls
		}
		choices = append(choices, map[string]any{"index": choice.Index, "message": message, "finish_reason": choice.FinishReason})
	}
	h.writeJSON(writer, id, map[string]any{"id": id, "object": "chat.completion", "created": time.Now().Unix(), "model": canonical.Model, "choices": choices, "usage": wireUsage(result.Usage)})
}

func (h *Handler) embeddings(ctx context.Context, writer *streaming.Writer, data []byte, id string) {
	var wire wireEmbedding
	if strictJSON(data, &wire) != nil || wire.EncodingFormat != "" && wire.EncodingFormat != "float" {
		h.writeError(writer, id, apiFailure("unsupported_embedding_request", 400))
		return
	}
	var input []string
	var one string
	if json.Unmarshal(wire.Input, &one) == nil {
		input = []string{one}
	} else {
		if json.Unmarshal(wire.Input, &input) != nil {
			h.writeError(writer, id, apiFailure("invalid_embedding_input", 400))
			return
		}
	}
	result, err := h.service.Embed(ctx, EmbeddingRequest{Model: wire.Model, Input: input, Dimensions: wire.Dimensions})
	if err != nil {
		h.writeError(writer, id, err)
		return
	}
	vectors := make([]any, 0, len(result.Data))
	for _, vector := range result.Data {
		vectors = append(vectors, map[string]any{"object": "embedding", "index": vector.Index, "embedding": vector.Vector})
	}
	h.writeJSON(writer, id, map[string]any{"object": "list", "model": wire.Model, "data": vectors, "usage": wireUsage(result.Usage)})
}

func wireUsage(usage Usage) any {
	if usage.InputTokens == nil && usage.OutputTokens == nil && usage.CacheTokens == nil && usage.ReasoningTokens == nil && len(usage.ProviderDetails) == 0 {
		return nil
	}
	var total *int64
	if usage.InputTokens != nil && usage.OutputTokens != nil && *usage.InputTokens <= math.MaxInt64-*usage.OutputTokens {
		value := *usage.InputTokens + *usage.OutputTokens
		total = &value
	}
	return map[string]any{"prompt_tokens": usage.InputTokens, "completion_tokens": usage.OutputTokens, "total_tokens": total,
		"prompt_tokens_details":     map[string]any{"cached_tokens": usage.CacheTokens},
		"completion_tokens_details": map[string]any{"reasoning_tokens": usage.ReasoningTokens}, "provider_details": usage.ProviderDetails}
}

func safeError(err error) (int, map[string]any) {
	status, code := 502, "upstream_error"
	var normalized *ProviderError
	if errors.As(err, &normalized) {
		// A fixed allowlist prevents raw text in backend errors reaching the wire.
		switch normalized.Code {
		case "inference_disabled", "unsupported_model", "invalid_request", "unsupported_parameter", "invalid_content", "unsupported_content", "invalid_stop", "unsupported_tool_call", "unsupported_tool", "invalid_response_format", "unsupported_response_format", "method_not_allowed", "unsupported_media_type", "unsupported_http_transport", "invalid_request_body", "unsupported_embedding_request", "invalid_embedding_input", "unsupported_embedding", "unsupported_request", "rate_limited", "upstream_auth", "deadline_exceeded", "cancelled", "stream_interrupted", "invalid_upstream_response", "internal_error", "response_too_large":
			code = normalized.Code
		}
		if normalized.HTTPStatus >= 400 && normalized.HTTPStatus <= 599 {
			status = normalized.HTTPStatus
		}
	}
	if errors.Is(err, context.DeadlineExceeded) {
		status, code = 504, "deadline_exceeded"
	}
	if errors.Is(err, context.Canceled) {
		status, code = 499, "cancelled"
	}
	return status, map[string]any{"message": code, "type": "gateway_error", "param": nil, "code": code}
}

func (h *Handler) writeError(writer *streaming.Writer, id string, err error) {
	if writer.Committed() {
		return
	}
	status, payload := safeError(err)
	body, _ := json.Marshal(map[string]any{"error": payload, "request_id": id})
	controller := http.NewResponseController(writer)
	_ = controller.SetWriteDeadline(time.Now().Add(h.options.WriteTimeout))
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	_, _ = writer.Write(append(body, '\n'))
}

func (h *Handler) writeJSON(writer *streaming.Writer, id string, value any) {
	body, err := json.Marshal(value)
	if err != nil || len(body) > h.options.MaxResponseBytes {
		h.writeError(writer, id, apiFailure("response_too_large", 502))
		return
	}
	if err := http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(h.options.WriteTimeout)); err != nil {
		h.writeError(writer, id, apiFailure("unsupported_http_transport", 503))
		return
	}
	writer.Header().Set("Content-Type", "application/json")
	_, _ = writer.Write(append(body, '\n'))
}

func (h *Handler) stream(parent context.Context, writer *streaming.Writer, request ChatRequest, includeUsage bool) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	encoder := &streaming.Encoder{Writer: writer, MaxFrameBytes: h.options.MaxFrameBytes, WriteTimeout: h.options.WriteTimeout}
	if err := http.NewResponseController(writer).SetWriteDeadline(time.Now().Add(h.options.WriteTimeout)); err != nil {
		h.writeError(writer, request.RequestID, apiFailure("unsupported_http_transport", 503))
		return
	}
	timer := time.AfterFunc(h.options.IdleTimeout, cancel)
	defer timer.Stop()
	created := time.Now().Unix()
	roleSent, finished, terminal, failed := false, false, false, false
	var callbackErr error
	var upstreamFailure error
	chunk := func(delta any, reason any, usage any, choices bool) error {
		list := []any{}
		if choices {
			list = append(list, map[string]any{"index": 0, "delta": delta, "finish_reason": reason})
		}
		return encoder.Frame(map[string]any{"id": request.RequestID, "object": "chat.completion.chunk", "created": created, "model": request.Model, "choices": list, "usage": usage})
	}
	emit := func(event StreamEvent) error {
		if callbackErr != nil {
			return callbackErr
		}
		if ctx.Err() != nil {
			callbackErr = ctx.Err()
			return callbackErr
		}
		timer.Stop()
		defer timer.Reset(h.options.IdleTimeout)
		if terminal || failed || event.ChoiceIndex != 0 || ValidateEvent(event) != nil {
			callbackErr = apiFailure("stream_interrupted", 502)
			cancel()
			return callbackErr
		}
		if event.Kind == ContentDelta && (event.Content.Type != "text" || !utf8.ValidString(event.Content.Text)) ||
			event.Kind == ToolDelta && (event.Tool.Index > 127 || !utf8.ValidString(event.Tool.Arguments) || !utf8.ValidString(event.Tool.Name)) {
			callbackErr = apiFailure("stream_interrupted", 502)
			cancel()
			return callbackErr
		}
		if finished && (event.Kind == ContentDelta || event.Kind == ToolDelta || event.Kind == Finish) {
			callbackErr = apiFailure("stream_interrupted", 502)
			cancel()
			return callbackErr
		}
		var err error
		switch event.Kind {
		case ContentDelta, ToolDelta, Finish:
			if !roleSent {
				err = chunk(map[string]any{"role": "assistant", "content": ""}, nil, nil, true)
				roleSent = true
			}
			if err != nil {
				break
			}
			switch event.Kind {
			case ContentDelta:
				if event.Content.Type != "text" {
					err = apiFailure("stream_interrupted", 502)
					break
				}
				err = chunk(map[string]any{"content": event.Content.Text}, nil, nil, true)
			case ToolDelta:
				if event.Tool.Index > 127 {
					err = apiFailure("stream_interrupted", 502)
					break
				}
				function := map[string]any{"arguments": event.Tool.Arguments}
				call := map[string]any{"index": event.Tool.Index, "function": function}
				if event.Tool.ID != "" {
					call["id"] = event.Tool.ID
					call["type"] = "function"
				}
				if event.Tool.Name != "" {
					function["name"] = event.Tool.Name
				}
				err = chunk(map[string]any{"tool_calls": []any{call}}, nil, nil, true)
			case Finish:
				finished = true
				err = chunk(map[string]any{}, event.FinishReason, nil, true)
			}
		case UsageEvent:
			if includeUsage {
				err = chunk(nil, nil, wireUsage(*event.Usage), false)
			}
		case TerminalSuccess:
			if !finished {
				err = apiFailure("stream_interrupted", 502)
			} else {
				terminal = true
			}
		case TerminalFailure:
			failed = true
			upstreamFailure = event.Error
			err = event.Error
		}
		if err != nil {
			callbackErr = err
			cancel()
		}
		return err
	}
	err := h.service.Stream(ctx, request, emit)
	timer.Stop()
	if callbackErr != nil {
		err = callbackErr
	}
	if err == nil && (!terminal || !finished || failed) {
		err = apiFailure("stream_interrupted", 502)
	}
	if err == nil && parent.Err() == nil && ctx.Err() == nil {
		_ = encoder.Done()
		return
	}
	if parent.Err() != nil {
		return
	}
	if upstreamFailure != nil {
		err = upstreamFailure
	}
	if err == nil || ctx.Err() != nil && callbackErr == nil {
		err = apiFailure("stream_interrupted", 504)
	}
	if !writer.Committed() {
		h.writeError(writer, request.RequestID, err)
		return
	}
	_, payload := safeError(err)
	// A postcommit error is a JSON error frame followed by close, without [DONE].
	_ = encoder.Frame(map[string]any{"error": payload, "request_id": request.RequestID})
}
