// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/service_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify service.go: coordinate inference API use cases through approved execution port and isolated fixtures.
//
// Boundaries / invariants:
// Preserve the production contract: No second retry owner or bypass of auth/accounting gates. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical types, validation, streaming and consumer-owned execution port where needed; no direct billing/provider orchestration.
//
// Verification expectations:
// Test delegation, unavailable dependencies and disabled dispatch.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
)

type fixtureBackend struct {
	calls  atomic.Int32
	stream func(context.Context, func(inference.StreamEvent) error) error
}

func (*fixtureBackend) FixtureOnly() bool { return true }
func (*fixtureBackend) Target() inference.Target {
	caps := inference.Capabilities{Chat: true, Streaming: true, Embeddings: true, Tools: true, ContextTokens: 1024, MaxOutputTokens: 512}
	return inference.Target{Identity: inference.Identity{ProviderID: "fixture", ModelID: "fixture", Version: "v1", EndpointID: "loopback"}, ModelCapabilities: caps, EndpointCapabilities: caps}
}
func (b *fixtureBackend) Complete(context.Context, inference.ChatRequest, int64) (inference.ChatResponse, error) {
	b.calls.Add(1)
	return inference.ChatResponse{Choices: []inference.Choice{{Message: inference.Message{Role: inference.Assistant, Content: []inference.Content{{Type: "text", Text: "fixture"}}}, FinishReason: inference.FinishStop}}}, nil
}
func (b *fixtureBackend) Stream(ctx context.Context, _ inference.ChatRequest, _ int64, emit func(inference.StreamEvent) error) error {
	b.calls.Add(1)
	if b.stream == nil {
		return nil
	}
	return b.stream(ctx, emit)
}
func (b *fixtureBackend) Embed(context.Context, inference.EmbeddingRequest) (inference.EmbeddingResponse, error) {
	b.calls.Add(1)
	return inference.EmbeddingResponse{Data: []inference.Embedding{{Index: 0, Vector: []float64{1, 2}}}}, nil
}
func fixtureService(t *testing.T, backend *fixtureBackend) *inference.Service {
	t.Helper()
	service, err := inference.NewFixtureService(backend, func(context.Context, inference.ChatRequest) (int64, error) { return 1, nil })
	if err != nil {
		t.Fatal(err)
	}
	return service
}
func TestServiceDisabledAndSingleDelegation(t *testing.T) {
	request := inference.ChatRequest{RequestID: "r", Model: "fixture", Deadline: time.Now().Add(time.Minute), Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "fixture"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 2}}
	if _, err := inference.NewService().Complete(context.Background(), request); err == nil {
		t.Fatal("public dispatch enabled")
	}
	backend := &fixtureBackend{}
	if _, err := fixtureService(t, backend).Complete(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if backend.calls.Load() != 1 {
		t.Fatal("extra attempt")
	}
}
