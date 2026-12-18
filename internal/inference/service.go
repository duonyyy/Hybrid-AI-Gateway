// FILE SPECIFICATION — L2 STANDARD
// Path: internal/inference/service.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Coordinate inference API use cases through approved execution port and isolated fixtures.
//
// Boundaries / invariants:
// No second retry owner or bypass of auth/accounting gates.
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

package inference

import (
	"context"
	"errors"
)

// Backend is a consumer-owned port implemented by provider.Client. Inference never
// imports provider, preserving the provider -> inference dependency direction.
type Backend interface {
	Complete(context.Context, ChatRequest, int64) (ChatResponse, error)
	Stream(context.Context, ChatRequest, int64, func(StreamEvent) error) error
	Embed(context.Context, EmbeddingRequest) (EmbeddingResponse, error)
	Target() Target
}

// FixtureBackend adds an explicit test-only binding. Contract tests wrap a client
// connected to httptest.Server. There is no production activation constructor.
type FixtureBackend interface {
	Backend
	FixtureOnly() bool
}

type TokenCounter func(context.Context, ChatRequest) (int64, error)

type Service struct {
	backend Backend
	count   TokenCounter
	fixture bool
}

func NewService() *Service { return &Service{} }

func NewFixtureService(backend FixtureBackend, count TokenCounter) (*Service, error) {
	if backend == nil || !backend.FixtureOnly() || count == nil {
		return nil, errors.New("explicit fixture backend and tokenizer required")
	}
	return &Service{backend: backend, count: count, fixture: true}, nil
}

func apiFailure(code string, status int) *ProviderError {
	return &ProviderError{Code: code, HTTPStatus: status, Dispatch: NotSent}
}

func (s *Service) enabled() bool {
	return s != nil && s.fixture && s.backend != nil && s.count != nil
}

func (s *Service) prepare(ctx context.Context, request ChatRequest) (int64, error) {
	if !s.enabled() {
		return 0, apiFailure("inference_disabled", 503)
	}
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	target := s.backend.Target()
	if request.Model != target.Identity.ModelID {
		return 0, apiFailure("unsupported_model", 400)
	}
	tokens, err := s.count(ctx, request)
	if err != nil {
		return 0, apiFailure("tokenization_failed", 400)
	}
	capabilities := EffectiveCapabilities(target.ModelCapabilities, target.EndpointCapabilities)
	if err := ValidateChat(request, capabilities, tokens); err != nil {
		return 0, apiFailure("invalid_request", 400)
	}
	return tokens, nil
}

func (s *Service) Complete(ctx context.Context, request ChatRequest) (ChatResponse, error) {
	tokens, err := s.prepare(ctx, request)
	if err != nil {
		return ChatResponse{}, err
	}
	return s.backend.Complete(ctx, request, tokens)
}

func (s *Service) Stream(ctx context.Context, request ChatRequest, emit func(StreamEvent) error) error {
	tokens, err := s.prepare(ctx, request)
	if err != nil {
		return err
	}
	return s.backend.Stream(ctx, request, tokens, emit)
}

func (s *Service) Embed(ctx context.Context, request EmbeddingRequest) (EmbeddingResponse, error) {
	if !s.enabled() {
		return EmbeddingResponse{}, apiFailure("inference_disabled", 503)
	}
	if err := ctx.Err(); err != nil {
		return EmbeddingResponse{}, err
	}
	target := s.backend.Target()
	capabilities := EffectiveCapabilities(target.ModelCapabilities, target.EndpointCapabilities)
	if request.Model != target.Identity.ModelID || ValidateEmbedding(request, capabilities) != nil {
		return EmbeddingResponse{}, apiFailure("unsupported_embedding", 400)
	}
	return s.backend.Embed(ctx, request)
}
