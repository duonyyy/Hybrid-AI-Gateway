// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/handler.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Expose scoped policy management and publication endpoints.
//
// Boundaries / invariants:
// No unapproved publication or bypass of audit transaction.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test admin authorization, stale version and errors.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package governance

import (
	"errors"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/tenant"
	"net/http"
)

type Handler struct{ store *Store }

func NewHandler(s *Store) (*Handler, error) {
	if s == nil {
		return nil, tenant.ErrInvalid
	}
	return &Handler{s}, nil
}
func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrConflict):
		tenant.WriteJSON(w, 409, map[string]string{"error": "policy_conflict"})
	case errors.Is(err, configuration.ErrSnapshot):
		tenant.WriteJSON(w, 503, map[string]string{"error": "policy_snapshot_unavailable"})
	default:
		tenant.WriteError(w, err)
	}
}
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /admin/v1/policies", h.create)
	mux.HandleFunc("GET /admin/v1/policies/{id}", h.get)
	mux.HandleFunc("POST /admin/v1/policies/{id}/versions", h.version)
	mux.HandleFunc("GET /admin/v1/policies/{id}/versions/{version}", h.getVersion)
	mux.HandleFunc("POST /admin/v1/policies/{id}/publish", h.publish)
	mux.HandleFunc("POST /admin/v1/policies/{id}/revoke", h.revoke)
	mux.HandleFunc("GET /v1/models", h.models)
}
func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	var in struct {
		ProjectID string `json:"project_id"`
		Name      string `json:"name"`
	}
	if tenant.Decode(w, r, &in) != nil {
		writeError(w, tenant.ErrInvalid)
		return
	}
	p, err := h.store.Create(r.Context(), a, in.ProjectID, in.Name)
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 201, p)
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	p, err := h.store.Get(r.Context(), a, r.PathValue("id"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, p)
}
func (h *Handler) getVersion(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	v, err := h.store.GetVersion(r.Context(), a, r.PathValue("id"), r.PathValue("version"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, v)
}
func (h *Handler) version(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	var in struct {
		ExpectedRevision int64      `json:"expected_revision"`
		Spec             PolicySpec `json:"spec"`
	}
	if tenant.Decode(w, r, &in) != nil {
		writeError(w, tenant.ErrInvalid)
		return
	}
	v, p, err := h.store.CreateVersion(r.Context(), a, r.PathValue("id"), in.ExpectedRevision, in.Spec)
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 201, map[string]any{"version": v, "policy": p})
}
func (h *Handler) publish(w http.ResponseWriter, r *http.Request) { h.change(w, r, false) }
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request)  { h.change(w, r, true) }
func (h *Handler) change(w http.ResponseWriter, r *http.Request, revoke bool) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	var in struct {
		ExpectedRevision int64  `json:"expected_revision"`
		VersionID        string `json:"version_id"`
	}
	if tenant.Decode(w, r, &in) != nil || revoke && in.VersionID != "" {
		writeError(w, tenant.ErrInvalid)
		return
	}
	var p Policy
	if revoke {
		p, err = h.store.Revoke(r.Context(), a, r.PathValue("id"), in.ExpectedRevision)
	} else {
		p, err = h.store.Publish(r.Context(), a, r.PathValue("id"), in.VersionID, in.ExpectedRevision)
	}
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, p)
}
func (h *Handler) models(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		writeError(w, err)
		return
	}
	items, next, err := h.store.Aliases(r.Context(), a, r.URL.Query().Get("after"))
	if err != nil {
		writeError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, struct {
		Object    string  `json:"object"`
		Data      []Alias `json:"data"`
		NextAfter string  `json:"next_after,omitempty"`
	}{"list", items, next})
}
