// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/handler.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Translate authorized catalog management requests and responses.
//
// Boundaries / invariants:
// Delegate storage and policy checks; never expose provider credentials.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test admin scope, invalid payload and authorized models.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"errors"
	"net/http"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
)

type Handler struct{ store *Store }

func NewHandler(store *Store) (*Handler, error) {
	if store == nil {
		return nil, tenant.ErrInvalid
	}
	return &Handler{store}, nil
}
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConflict):
		tenant.WriteJSON(w, 409, map[string]any{"error": map[string]string{"code": "catalog_conflict", "message": "catalog_conflict"}})
	case errors.Is(err, ErrEndpointDenied):
		tenant.WriteJSON(w, 403, map[string]any{"error": map[string]string{"code": "endpoint_denied", "message": "endpoint_denied"}})
	default:
		tenant.WriteError(w, err)
	}
}
func decision(w http.ResponseWriter, r *http.Request, scope string) (tenant.AuthContext, bool) {
	a, err := tenant.FromContext(r.Context())
	if err == nil {
		err = a.Require(scope, a.TenantID(), a.ProjectID())
	}
	if err != nil {
		writeError(w, err)
		return tenant.AuthContext{}, false
	}
	return a, true
}
func (h *Handler) Register(mux *http.ServeMux) {
	for resource, path := range map[Resource]string{Providers: "providers", Credentials: "provider-credentials", Models: "models", Versions: "model-versions", Endpoints: "endpoints", Prices: "model-pricing"} {
		mux.HandleFunc("POST /admin/v1/"+path, func(w http.ResponseWriter, r *http.Request) { h.create(w, r, resource) })
		mux.HandleFunc("GET /admin/v1/"+path, func(w http.ResponseWriter, r *http.Request) { h.list(w, r, resource) })
		mux.HandleFunc("PATCH /admin/v1/"+path+"/{id}/state", func(w http.ResponseWriter, r *http.Request) { h.state(w, r, resource) })
	}
	mux.HandleFunc("PATCH /admin/v1/models/{id}/visibility", h.visibility)
	mux.HandleFunc("GET /admin/v1/model-pricing/{id}", h.priceHistory)
	mux.HandleFunc("GET /admin/v1/endpoints/{id}/history", h.targetHistory)
	// Public model visibility is owned by published policy aliases (M2-T03).
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request, resource Resource) {
	a, ok := decision(w, r, tenant.ScopeCatalogRead)
	if !ok {
		return
	}
	result, err := h.store.List(r.Context(), a, resource, r.URL.Query().Get("model_id"), r.URL.Query().Get("after"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, result)
}
func (h *Handler) visible(w http.ResponseWriter, r *http.Request) {
	a, ok := decision(w, r, tenant.ScopeInference)
	if !ok {
		return
	}
	values, next, err := h.store.ListVisible(r.Context(), a, r.URL.Query().Get("after"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, struct {
		Object    string         `json:"object"`
		Data      []VisibleModel `json:"data"`
		NextAfter string         `json:"next_after,omitempty"`
	}{"list", values, next})
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request, resource Resource) {
	a, ok := decision(w, r, tenant.ScopeCatalogWrite)
	if !ok {
		return
	}
	var result any
	var err error
	switch resource {
	case Providers:
		var in struct {
			Name string `json:"name"`
			Kind Kind   `json:"kind"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreateProvider(r.Context(), a, in.Name, in.Kind)
		}
	case Credentials:
		var in struct {
			ProviderID string `json:"provider_id"`
			Reference  string `json:"reference"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreateCredential(r.Context(), a, in.ProviderID, in.Reference)
		}
	case Models:
		var in struct {
			ProviderID   string                 `json:"provider_id"`
			ProjectID    string                 `json:"project_id"`
			Name         string                 `json:"name"`
			Capabilities inference.Capabilities `json:"capabilities"`
			Visible      bool                   `json:"visible"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreateModel(r.Context(), a, Model{ProviderID: in.ProviderID, ProjectID: in.ProjectID, Name: in.Name, Capabilities: in.Capabilities, Visible: in.Visible})
		}
	case Versions:
		var in struct {
			ModelID        string                 `json:"model_id"`
			Version        string                 `json:"version"`
			UpstreamModel  string                 `json:"upstream_model"`
			Capabilities   inference.Capabilities `json:"capabilities"`
			UsageReporting UsageReporting         `json:"usage_reporting"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreateVersion(r.Context(), a, ModelVersion{ModelID: in.ModelID, Version: in.Version, UpstreamModel: in.UpstreamModel, Capabilities: in.Capabilities, UsageReporting: in.UsageReporting})
		}
	case Endpoints:
		var in struct {
			VersionID      string                 `json:"version_id"`
			CredentialID   string                 `json:"credential_id"`
			BaseURL        string                 `json:"base_url"`
			PolicyID       string                 `json:"policy_id"`
			Region         string                 `json:"region"`
			CapacityDomain string                 `json:"capacity_domain"`
			Capabilities   inference.Capabilities `json:"capabilities"`
			UsageReporting UsageReporting         `json:"usage_reporting"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreateEndpoint(r.Context(), a, Endpoint{VersionID: in.VersionID, CredentialID: in.CredentialID, BaseURL: in.BaseURL, PolicyID: in.PolicyID, Region: in.Region, CapacityDomain: in.CapacityDomain, Capabilities: in.Capabilities, UsageReporting: in.UsageReporting})
		}
	case Prices:
		var in struct {
			VersionID       string    `json:"version_id"`
			Version         int64     `json:"version"`
			Currency        string    `json:"currency"`
			UnitTokens      int64     `json:"unit_tokens"`
			InputMicros     int64     `json:"input_micros"`
			OutputMicros    int64     `json:"output_micros"`
			CacheMicros     int64     `json:"cache_micros"`
			ReasoningMicros int64     `json:"reasoning_micros"`
			EffectiveFrom   time.Time `json:"effective_from"`
		}
		if err = tenant.Decode(w, r, &in); err == nil {
			result, err = h.store.CreatePricing(r.Context(), a, Pricing{VersionID: in.VersionID, Version: in.Version, Currency: in.Currency, UnitTokens: in.UnitTokens, InputMicros: in.InputMicros, OutputMicros: in.OutputMicros, CacheMicros: in.CacheMicros, ReasoningMicros: in.ReasoningMicros, EffectiveFrom: in.EffectiveFrom})
		}
	default:
		err = tenant.ErrInvalid
	}
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 201, result)
}
func (h *Handler) state(w http.ResponseWriter, r *http.Request, resource Resource) {
	a, ok := decision(w, r, tenant.ScopeCatalogWrite)
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
		Active   *bool `json:"active"`
	}
	if tenant.Decode(w, r, &in) != nil || in.Active == nil {
		writeError(w, tenant.ErrInvalid)
		return
	}
	result, err := h.store.SetActive(r.Context(), a, resource, r.PathValue("id"), in.Revision, *in.Active)
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, result)
}
func (h *Handler) visibility(w http.ResponseWriter, r *http.Request) {
	a, ok := decision(w, r, tenant.ScopeCatalogWrite)
	if !ok {
		return
	}
	var in struct {
		Revision int64 `json:"revision"`
		Visible  *bool `json:"visible"`
	}
	if tenant.Decode(w, r, &in) != nil || in.Visible == nil {
		writeError(w, tenant.ErrInvalid)
		return
	}
	result, err := h.store.SetVisibility(r.Context(), a, r.PathValue("id"), in.Revision, *in.Visible)
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, result)
}
func (h *Handler) priceHistory(w http.ResponseWriter, r *http.Request) {
	a, ok := decision(w, r, tenant.ScopeCatalogRead)
	if !ok {
		return
	}
	result, err := h.store.HistoricalPricing(r.Context(), a, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, result)
}
func (h *Handler) targetHistory(w http.ResponseWriter, r *http.Request) {
	a, ok := decision(w, r, tenant.ScopeCatalogRead)
	if !ok {
		return
	}
	result, err := h.store.ResolveTarget(r.Context(), a, r.PathValue("id"), true)
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, struct {
		Provider Provider     `json:"provider"`
		Model    Model        `json:"model"`
		Version  ModelVersion `json:"version"`
		Endpoint Endpoint     `json:"endpoint"`
	}{result.Provider, result.Model, result.Version, result.Endpoint})
}
