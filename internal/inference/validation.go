// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/validation.go
// Milestone: M1
// Owner: M1-T01
//
// Purpose / responsibilities:
// Validate canonical request fields, limits and capability constraints.
//
// Boundaries / invariants:
// Reject unsupported fields; no silent truncation or upstream URL override.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test malformed requests, bounds and unsupported features.
//
// Task requirement context: GW-M1-T01-R01, GW-M1-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M1-PROVIDER-INFERENCE/M1-T01-CANONICAL-CONTRACTS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"io"
	"math"
	"net/url"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Decode rejects unknown fields at every typed nesting level and trailing values.
func Decode(reader io.Reader, target any) error {
	const limit = 16 << 20
	data, err := io.ReadAll(io.LimitReader(reader, limit+1))
	if err != nil {
		return err
	}
	if len(data) > limit || !utf8.Valid(data) || bytes.Equal(bytes.TrimSpace(data), []byte("null")) {
		return invalid("JSON document")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if decoder.Decode(&extra) != io.EOF {
		return invalid("trailing JSON")
	}
	return nil
}

func invalid(field string) error { return fmt.Errorf("invalid or unsupported %s", field) }

// inputTokens must be measured by the selected model tokenizer, including tools and media.
func ValidateChat(r ChatRequest, c Capabilities, inputTokens int64) error {
	if r.RequestID == "" || r.Model == "" || len(r.Messages) == 0 || r.Deadline.IsZero() {
		return invalid("required fields")
	}
	if !c.Chat || (r.Stream && !c.Streaming) {
		return invalid("chat/stream")
	}
	n := r.Parameters.MaxOutputTokens
	if inputTokens < 0 || n <= 0 || n > c.MaxOutputTokens || inputTokens > c.ContextTokens || n > c.ContextTokens-inputTokens {
		return invalid("token limits")
	}
	for _, v := range []*float64{r.Parameters.Temperature, r.Parameters.TopP} {
		if v != nil && (math.IsNaN(*v) || math.IsInf(*v, 0) || !c.Sampling) {
			return invalid("sampling")
		}
	}
	if v := r.Parameters.Temperature; v != nil && (*v < 0 || *v > 2) {
		return invalid("temperature")
	}
	if v := r.Parameters.TopP; v != nil && (*v <= 0 || *v > 1) {
		return invalid("top_p")
	}
	if len(r.Parameters.Stop) > 0 && !c.Stop {
		return invalid("stop")
	}
	for _, s := range r.Parameters.Stop {
		if s == "" {
			return invalid("stop")
		}
	}
	if len(r.Tools) > 0 && !c.Tools {
		return invalid("tools")
	}
	names := map[string]bool{}
	for _, t := range r.Tools {
		if t.Name == "" || names[t.Name] || !validSchema(t.Parameters) {
			return invalid("tool definition")
		}
		names[t.Name] = true
	}
	if r.Output != nil {
		if !c.StructuredOutput {
			return invalid("structured output")
		}
		if r.Output.Type != "json_object" && r.Output.Type != "json_schema" {
			return invalid("output type")
		}
		if r.Output.Type == "json_schema" && !validSchema(r.Output.Schema) {
			return invalid("schema")
		}
		if r.Output.Name != "" && !regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`).MatchString(r.Output.Name) {
			return invalid("schema name")
		}
		if r.Output.Type == "json_object" && (len(r.Output.Schema) > 0 || r.Output.Name != "" || r.Output.Strict != nil) {
			return invalid("schema")
		}
	}
	for _, m := range r.Messages {
		switch m.Role {
		case System, Developer, User, Assistant, Tool:
		default:
			return invalid("role")
		}
		if len(m.Content) == 0 && len(m.ToolCalls) == 0 {
			return invalid("message")
		}
		if (m.Role == Tool) != (m.ToolCallID != "") {
			return invalid("tool_call_id")
		}
		if len(m.ToolCalls) > 0 && (m.Role != Assistant || !c.Tools) {
			return invalid("tool calls")
		}
		for _, t := range m.ToolCalls {
			if t.ID == "" || t.Name == "" || !object([]byte(t.Arguments)) {
				return invalid("tool call")
			}
		}
		for _, part := range m.Content {
			switch part.Type {
			case "text":
				if part.Text == "" || part.URL != "" || part.MIME != "" {
					return invalid("text")
				}
			case "image", "audio":
				if !mediaURL(part.URL) || part.Text != "" || (part.Type == "image" && !c.Images) || (part.Type == "audio" && !c.Audio) {
					return invalid("media")
				}
			default:
				return invalid("content type")
			}
		}
	}
	return nil
}
func ValidateEmbedding(r EmbeddingRequest, c Capabilities) error {
	if !c.Embeddings || r.Model == "" || len(r.Input) == 0 {
		return invalid("embedding")
	}
	if r.Dimensions != nil && (!c.EmbeddingDimensions || *r.Dimensions <= 0) {
		return invalid("dimensions")
	}
	for _, s := range r.Input {
		if s == "" {
			return invalid("input")
		}
	}
	return nil
}

func object(raw json.RawMessage) bool {
	var m map[string]json.RawMessage
	return json.Unmarshal(raw, &m) == nil && m != nil
}
func mediaURL(s string) bool {
	u, err := url.Parse(s)
	if err != nil {
		return false
	}
	if u.Scheme == "https" {
		return u.Host != "" && u.User == nil
	}
	if u.Scheme != "data" {
		return false
	}
	prefix, data, ok := strings.Cut(s, ",")
	if !ok || !strings.HasSuffix(prefix, ";base64") || data == "" {
		return false
	}
	_, err = base64.StdEncoding.Strict().DecodeString(data)
	return err == nil
}

func validSchema(raw json.RawMessage) bool {
	if !object(raw) {
		return false
	}
	var document any
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.UseNumber()
	if decoder.Decode(&document) != nil {
		return false
	}
	compiler := jsonschema.NewCompiler()
	// Only in-memory and local fragment references are permitted, never remote IO.
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	const name = "urn:gateway:schema"
	if compiler.AddResource(name, document) != nil {
		return false
	}
	_, err := compiler.Compile(name)
	return err == nil
}

func ValidateUsage(u Usage) error {
	for _, v := range []*int64{u.InputTokens, u.OutputTokens, u.CacheTokens, u.ReasoningTokens} {
		if v != nil && *v < 0 {
			return invalid("usage")
		}
	}
	for _, v := range u.ProviderCounters {
		if v < 0 {
			return invalid("provider usage")
		}
	}
	return nil
}
func ValidateEvent(e StreamEvent) error {
	count := 0
	if e.Content != nil {
		count++
	}
	if e.Tool != nil {
		count++
	}
	if e.Usage != nil {
		count++
	}
	if e.Error != nil {
		count++
	}
	if e.FinishReason != "" {
		count++
	}
	if e.ChoiceIndex < 0 {
		return invalid("choice index")
	}
	switch e.Kind {
	case ContentDelta:
		if count != 1 || e.Content == nil {
			return invalid("content event")
		}
	case ToolDelta:
		if count != 1 || e.Tool == nil || e.Tool.Index < 0 {
			return invalid("tool event")
		}
	case UsageEvent:
		if count != 1 || e.Usage == nil {
			return invalid("usage event")
		}
		return ValidateUsage(*e.Usage)
	case Finish:
		if count != 1 {
			return invalid("finish event")
		}
		switch e.FinishReason {
		case FinishStop, FinishLength, FinishTools, FinishFiltered:
		default:
			return invalid("finish reason")
		}
	case TerminalFailure:
		if count != 1 || e.Error == nil {
			return invalid("failure event")
		}
	case TerminalSuccess:
		if count != 0 {
			return invalid("success event")
		}
	default:
		return invalid("event kind")
	}
	return nil
}
