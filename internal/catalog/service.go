// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/service.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Coordinate authorized catalog operations and registered target resolution.
//
// Boundaries / invariants:
// Do not execute inference or own policy publication.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test capability resolution, version history and endpoint validation.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"context"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/anthropic"
	"hybrid-ai-gateway/internal/provider/compatible"
	"hybrid-ai-gateway/internal/provider/gemini"
	"hybrid-ai-gateway/internal/provider/openai"
	"hybrid-ai-gateway/internal/tenant"
)

// SecretResolver is the approved secret-management integration boundary.
// Backends must authorize the tenant/provider/reference binding and return the
// same immutable secret-version binding. No environment lookup is inferred.
type SecretRequest struct{ TenantID, ProviderID, ReferenceID, Reference string }
type ResolvedCredential struct {
	Binding SecretRequest
	Secret  Credential
}

func (ResolvedCredential) String() string     { return "resolved credential [REDACTED]" }
func (r ResolvedCredential) GoString() string { return r.String() }

type SecretResolver interface {
	Resolve(context.Context, SecretRequest) (ResolvedCredential, error)
}

type Factory struct {
	store   *Store
	secrets SecretResolver
}

func NewFactory(store *Store, secrets SecretResolver) (*Factory, error) {
	if store == nil {
		return nil, tenant.ErrInvalid
	}
	return &Factory{store, secrets}, nil
}

// RegisteredClient adds authorization checks to the existing M1 client, without
// translating provider payloads or constructing another HTTP transport layer.
// It is not installed as a public production inference backend in M2.
type RegisteredClient struct {
	client     *provider.Client
	store      *Store
	principal  tenant.AuthContext
	endpointID string
	target     inference.Target
}

func (*RegisteredClient) String() string             { return "registered provider client [REDACTED]" }
func (c *RegisteredClient) GoString() string         { return c.String() }
func (c *RegisteredClient) Target() inference.Target { return c.target }
func (c *RegisteredClient) Close()                   { c.client.Close() }
func (c *RegisteredClient) check(ctx context.Context) error {
	_, err := c.store.ResolveTarget(ctx, c.principal, c.endpointID, false)
	return err
}
func (c *RegisteredClient) Complete(ctx context.Context, r inference.ChatRequest, n int64) (inference.ChatResponse, error) {
	if err := c.check(ctx); err != nil {
		return inference.ChatResponse{}, err
	}
	return c.client.Complete(ctx, r, n)
}
func (c *RegisteredClient) Stream(ctx context.Context, r inference.ChatRequest, n int64, emit func(inference.StreamEvent) error) error {
	if err := c.check(ctx); err != nil {
		return err
	}
	return c.client.Stream(ctx, r, n, emit)
}
func (c *RegisteredClient) Embed(ctx context.Context, r inference.EmbeddingRequest) (inference.EmbeddingResponse, error) {
	if err := c.check(ctx); err != nil {
		return inference.EmbeddingResponse{}, err
	}
	return c.client.Embed(ctx, r)
}
func (f *Factory) Client(ctx context.Context, a tenant.AuthContext, endpointID string) (*RegisteredClient, error) {
	resolved, err := f.store.ResolveTarget(ctx, a, endpointID, false)
	if err != nil {
		return nil, err
	}
	guard, err := f.store.security.Bind(a.TenantID(), resolved.Provider.Kind, resolved.Endpoint.PolicyID, resolved.Endpoint.BaseURL)
	if err != nil {
		return nil, err
	}
	key := ""
	if resolved.Endpoint.CredentialID != "" {
		if f.secrets == nil {
			return nil, tenant.ErrUnavailable
		}
		request := SecretRequest{a.TenantID(), resolved.Provider.ID, resolved.Credential.ID, resolved.Credential.Reference}
		bounded, cancel := context.WithTimeout(ctx, 3*time.Second)
		credential, err := f.secrets.Resolve(bounded, request)
		cancel()
		if err != nil || credential.Binding != request || credential.Secret.Reveal() == "" {
			return nil, tenant.ErrUnavailable
		}
		key = credential.Secret.Reveal()
	}
	config := provider.Config{BaseURL: resolved.Endpoint.BaseURL, Target: resolved.Target, UpstreamModel: resolved.Version.UpstreamModel, APIKey: key, Timeout: 30 * time.Second, MaxResponseBytes: 8 << 20, EndpointPolicy: guard}
	var client *provider.Client
	switch resolved.Provider.Kind {
	case OpenAI:
		client, err = openai.New(config)
	case Anthropic:
		client, err = anthropic.New(config)
	case Gemini:
		client, err = gemini.New(config)
	default:
		client, err = compatible.New(config, compatible.Protocol(resolved.Provider.Kind))
	}
	if err != nil {
		return nil, tenant.ErrUnavailable
	}
	return &RegisteredClient{client, f.store, a, endpointID, resolved.Target}, nil
}
