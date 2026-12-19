// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/contracts.go
// Milestone: M1
// Owner: M1-T01
//
// Purpose / responsibilities:
// Define canonical inference request, response and usage representation.
//
// Boundaries / invariants:
// No provider-specific network behavior; unknown usage distinct from zero.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test schema, capability and presence semantics.
//
// Task requirement context: GW-M1-T01-R01, GW-M1-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M1-PROVIDER-INFERENCE/M1-T01-CANONICAL-CONTRACTS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

type Role string

const (
	System    Role = "system"
	Developer Role = "developer"
	User      Role = "user"
	Assistant Role = "assistant"
	Tool      Role = "tool"
)

type Identity struct {
	ProviderID string `json:"provider_id"`
	ModelID    string `json:"model_id"`
	Version    string `json:"version"`
	EndpointID string `json:"endpoint_id"`
}
type Content struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
	URL  string `json:"url,omitempty"`
	MIME string `json:"mime,omitempty"`
}
type ToolDefinition struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}
type ToolCall struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}
type Message struct {
	Role       Role       `json:"role"`
	Content    []Content  `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
}
type StructuredOutput struct {
	Name   string          `json:"name,omitempty"`
	Strict *bool           `json:"strict,omitempty"`
	Type   string          `json:"type"`
	Schema json.RawMessage `json:"schema,omitempty"`
}
type GenerationParameters struct {
	MaxOutputTokens int64    `json:"max_output_tokens"`
	Temperature     *float64 `json:"temperature,omitempty"`
	TopP            *float64 `json:"top_p,omitempty"`
	Stop            []string `json:"stop,omitempty"`
}
type ChatRequest struct {
	RequestID  string               `json:"request_id"`
	Model      string               `json:"model"`
	Messages   []Message            `json:"messages"`
	Tools      []ToolDefinition     `json:"tools,omitempty"`
	Output     *StructuredOutput    `json:"output,omitempty"`
	Parameters GenerationParameters `json:"parameters"`
	Stream     bool                 `json:"stream"`
	Deadline   time.Time            `json:"deadline"`
}

// Nil counters represent unavailable measurements. A pointer to zero is verified zero.
type Usage struct {
	InputTokens      *int64                     `json:"input_tokens"`
	OutputTokens     *int64                     `json:"output_tokens"`
	CacheTokens      *int64                     `json:"cache_tokens"`
	ReasoningTokens  *int64                     `json:"reasoning_tokens"`
	Provenance       string                     `json:"provenance,omitempty"`
	ProviderCounters map[string]int64           `json:"provider_counters,omitempty"`
	ProviderDetails  map[string]json.RawMessage `json:"provider_details,omitempty"`
}
type FinishReason string

const (
	FinishStop     FinishReason = "stop"
	FinishLength   FinishReason = "length"
	FinishTools    FinishReason = "tool_calls"
	FinishFiltered FinishReason = "content_filter"
)

type Choice struct {
	Index        int          `json:"index"`
	Message      Message      `json:"message"`
	FinishReason FinishReason `json:"finish_reason"`
}
type ChatResponse struct {
	ID         string   `json:"id"`
	Target     Identity `json:"target"`
	Choices    []Choice `json:"choices"`
	Usage      Usage    `json:"usage"`
	UpstreamID string   `json:"upstream_id,omitempty"`
}
type Capabilities struct {
	EmbeddingDimensions bool `json:"embedding_dimensions"`

	Chat bool `json:"chat"`

	Embeddings bool `json:"embeddings"`

	Streaming bool `json:"streaming"`

	Images bool `json:"images"`

	Audio bool `json:"audio"`

	Tools bool `json:"tools"`

	StructuredOutput bool `json:"structured_output"`

	Sampling bool `json:"sampling"`

	Stop bool `json:"stop"`

	ContextTokens int64 `json:"context_tokens"`

	MaxOutputTokens int64 `json:"max_output_tokens"`
}

// UnmarshalJSON reads capability documents stored by the earlier M2 implementation.
// New writes use the canonical OpenAPI names. Conflicting spellings fail closed.
func (c *Capabilities) UnmarshalJSON(data []byte) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if fields == nil {
		return fmt.Errorf("invalid capabilities")
	}
	for legacy, canonical := range map[string]string{
		"embedding__dimensions": "embedding_dimensions",
		"structured__output":    "structured_output",
		"context__tokens":       "context_tokens",
		"max__output__tokens":   "max_output_tokens",
	} {
		if value, exists := fields[legacy]; exists {
			if _, conflict := fields[canonical]; conflict {
				return fmt.Errorf("conflicting capability names")
			}
			fields[canonical] = value
			delete(fields, legacy)
		}
	}
	normalized, err := json.Marshal(fields)
	if err != nil {
		return err
	}
	type plain Capabilities
	var decoded plain
	decoder := json.NewDecoder(bytes.NewReader(normalized))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*c = Capabilities(decoded)
	return nil
}

type Target struct {
	Identity Identity `json:"identity"`

	ModelCapabilities Capabilities `json:"model_capabilities"`

	EndpointCapabilities Capabilities `json:"endpoint_capabilities"`

	CredentialRef string `json:"credential_ref"`

	Region string `json:"region"`

	CapacityDomain string `json:"capacity_domain"`
}
type EmbeddingRequest struct {
	Model      string   `json:"model"`
	Input      []string `json:"input"`
	Dimensions *int     `json:"dimensions,omitempty"`
}
type Embedding struct {
	Index  int       `json:"index"`
	Vector []float64 `json:"vector"`
}
type EmbeddingResponse struct {
	Target Identity    `json:"target"`
	Data   []Embedding `json:"data"`
	Usage  Usage       `json:"usage"`
}
type DispatchCertainty string

const (
	NotSent      DispatchCertainty = "NOT_SENT"
	PossiblySent DispatchCertainty = "POSSIBLY_SENT"
	Confirmed    DispatchCertainty = "CONFIRMED"
)

type ProviderError struct {
	Code       string            `json:"code"`
	HTTPStatus int               `json:"http_status"`
	RetryHint  bool              `json:"retry_hint"`
	Dispatch   DispatchCertainty `json:"dispatch"`
	Usage      Usage             `json:"usage"`
	RetryAfter time.Duration     `json:"retry_after"`
}

func (e ProviderError) Error() string { return e.Code }

type ToolCallDelta struct {
	Index     int    `json:"index"`
	ID        string `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}
type EventKind string

const (
	ContentDelta    EventKind = "content_delta"
	ToolDelta       EventKind = "tool_delta"
	Finish          EventKind = "finish"
	UsageEvent      EventKind = "usage"
	TerminalSuccess EventKind = "terminal_success"
	TerminalFailure EventKind = "terminal_failure"
)

// Usage may arrive independently of finish and terminal events. Settlement is owned by billing.
type StreamEvent struct {
	Kind EventKind `json:"kind"`

	ChoiceIndex int `json:"choice_index"`

	Content *Content `json:"content,omitempty"`

	Tool *ToolCallDelta `json:"tool,omitempty"`

	FinishReason FinishReason `json:"finish_reason,omitempty"`

	Usage *Usage `json:"usage,omitempty"`

	Error *ProviderError `json:"error,omitempty"`
}

// Commitment records actual downstream operations, including headers and explicit flushes.
type ResponseCommitment struct {
	HeadersWritten bool `json:"headers_written"`

	BodyWritten bool `json:"body_written"`

	Flushed bool `json:"flushed"`
}

func (c ResponseCommitment) Committed() bool { return c.HeadersWritten || c.BodyWritten || c.Flushed }

type Cancellation struct {
	Requested bool `json:"requested"`

	UpstreamStopped bool `json:"upstream_stopped"`

	Dispatch DispatchCertainty `json:"dispatch"`
}

// EffectiveCapabilities intersects independently approved model and endpoint limits.
func EffectiveCapabilities(a, b Capabilities) Capabilities {
	return Capabilities{Chat: a.Chat && b.Chat, Embeddings: a.Embeddings && b.Embeddings, Streaming: a.Streaming && b.Streaming, Images: a.Images && b.Images, Audio: a.Audio && b.Audio, Tools: a.Tools && b.Tools, StructuredOutput: a.StructuredOutput && b.StructuredOutput, Sampling: a.Sampling && b.Sampling, Stop: a.Stop && b.Stop, EmbeddingDimensions: a.EmbeddingDimensions && b.EmbeddingDimensions, ContextTokens: min(a.ContextTokens, b.ContextTokens), MaxOutputTokens: min(a.MaxOutputTokens, b.MaxOutputTokens)}
}
