// FILE SPECIFICATION — L2 STANDARD
// Path: internal/tenant/handler.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Expose scoped tenant and project administrative operations.
//
// Boundaries / invariants:
// Do not bypass admin authorization or leak unrelated tenants.
//
// Dependency boundary:
// Scoped identity contracts and PostgreSQL persistence; no global tenant state.
//
// Verification expectations:
// Test create/list scope, invalid input and denial.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package tenant

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

func WriteError(w http.ResponseWriter, err error) {
	status, code := http.StatusServiceUnavailable, "identity_unavailable"
	switch {
	case errors.Is(err, ErrUnauthenticated):
		status, code = http.StatusUnauthorized, "unauthenticated"
		w.Header().Set("WWW-Authenticate", "Bearer")
	case errors.Is(err, ErrForbidden):
		status, code = http.StatusForbidden, "forbidden"
	case errors.Is(err, ErrInvalid):
		status, code = http.StatusBadRequest, "invalid_request"
	case errors.Is(err, ErrNotFound):
		status, code = http.StatusNotFound, "not_found"
	case errors.Is(err, ErrUnknownOutcome):
		code = "outcome_unknown"
	}
	body := map[string]string{"code": code, "message": code}
	var unknown *UnknownOutcome
	if errors.As(err, &unknown) {
		body["operation_id"] = unknown.OperationID
		body["resource_id"] = unknown.ResourceID
	}
	WriteJSON(w, status, map[string]any{"error": body})
}
func WriteJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Vary", "Authorization")
	w.WriteHeader(status)
	// The only values passed here are concrete JSON-compatible DTOs. A client
	// disconnect is not retried and cannot cause a credential to be reissued.
	_ = json.NewEncoder(w).Encode(value)
}
func Decode(w http.ResponseWriter, r *http.Request, value any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(value); err != nil {
		return ErrInvalid
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalid
	}
	return nil
}

type Handler struct{ store *Store }

func NewHandler(store *Store) (*Handler, error) {
	if store == nil {
		return nil, ErrInvalid
	}
	return &Handler{store}, nil
}
func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /admin/v1/tenant", h.get)
	mux.HandleFunc("PATCH /admin/v1/tenant", h.update)
	mux.HandleFunc("GET /admin/v1/projects", h.projects)
	mux.HandleFunc("POST /admin/v1/projects", h.createProject)
	mux.HandleFunc("PATCH /admin/v1/projects/{id}", h.updateProject)
}
func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	a, err := FromContext(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	result, err := h.store.Get(r.Context(), a)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, 200, result)
}
func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	a, err := FromContext(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	var in struct {
		Name   string `json:"name"`
		Active *bool  `json:"active"`
	}
	if Decode(w, r, &in) != nil || in.Active == nil {
		WriteError(w, ErrInvalid)
		return
	}
	result, err := h.store.Update(r.Context(), a, in.Name, *in.Active)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, 200, result)
}
func (h *Handler) projects(w http.ResponseWriter, r *http.Request) {
	a, err := FromContext(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	result, err := h.store.ListProjects(r.Context(), a)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, 200, map[string]any{"data": result, "limit": 100})
}
func (h *Handler) createProject(w http.ResponseWriter, r *http.Request) {
	a, err := FromContext(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if Decode(w, r, &in) != nil {
		WriteError(w, ErrInvalid)
		return
	}
	result, err := h.store.CreateProject(r.Context(), a, in.Name)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, 201, result)
}
func (h *Handler) updateProject(w http.ResponseWriter, r *http.Request) {
	a, err := FromContext(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	var in struct {
		Name   string `json:"name"`
		Active *bool  `json:"active"`
	}
	if Decode(w, r, &in) != nil || in.Active == nil {
		WriteError(w, ErrInvalid)
		return
	}
	result, err := h.store.UpdateProject(r.Context(), a, r.PathValue("id"), in.Name, *in.Active)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, 200, result)
}
