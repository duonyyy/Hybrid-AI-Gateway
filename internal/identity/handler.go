// FILE SPECIFICATION — L2 STANDARD
// Path: internal/identity/handler.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Expose authorized API key issuance, rotation and revocation operations.
//
// Boundaries / invariants:
// Plaintext key only at issuance; no unauthorized administrative scope.
//
// Dependency boundary:
// Scoped tenant context, cryptographic verification and persistence; no routing or provider dispatch.
//
// Verification expectations:
// Test issuance disclosure, revocation and authorization.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package identity

import (
	"hybrid-ai-gateway/internal/tenant"
	"net/http"
)

type Handler struct{ store *Store }

func NewHandler(store *Store) (*Handler, error) {
	if store == nil {
		return nil, tenant.ErrInvalid
	}
	return &Handler{store}, nil
}
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/api-keys", h.list)
	mux.HandleFunc("POST /admin/v1/api-keys", h.issue)
	mux.HandleFunc("POST /admin/v1/api-keys/{id}/rotate", h.rotate)
	mux.HandleFunc("DELETE /admin/v1/api-keys/{id}", h.revoke)
}
func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	keys, err := h.store.List(r.Context(), a)
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	tenant.WriteJSON(w, 200, map[string]any{"data": keys, "limit": 100})
}
func (h *Handler) issue(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	var in IssueRequest
	if tenant.Decode(w, r, &in) != nil {
		tenant.WriteError(w, tenant.ErrInvalid)
		return
	}
	key, secret, err := h.store.Issue(r.Context(), a, in)
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	tenant.WriteJSON(w, 201, struct {
		Key    Key    `json:"key"`
		Secret string `json:"secret"`
	}{key, secret.Reveal()})
}
func (h *Handler) rotate(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	key, secret, err := h.store.Rotate(r.Context(), a, r.PathValue("id"))
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	tenant.WriteJSON(w, 201, struct {
		Key    Key    `json:"key"`
		Secret string `json:"secret"`
	}{key, secret.Reveal()})
}
func (h *Handler) revoke(w http.ResponseWriter, r *http.Request) {
	a, err := tenant.FromContext(r.Context())
	if err != nil {
		tenant.WriteError(w, err)
		return
	}
	if err = h.store.Revoke(r.Context(), a, r.PathValue("id")); err != nil {
		tenant.WriteError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}
