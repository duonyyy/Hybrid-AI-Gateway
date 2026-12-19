// FILE SPECIFICATION — L2 STANDARD
// Path: internal/audit/event.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Define scoped administrative audit event identity and safe metadata.
//
// Boundaries / invariants:
// No raw prompts, provider secrets or editable historical facts.
//
// Dependency boundary:
// Scoped identity and persistence contracts; transaction ownership belongs to the administrative use case.
//
// Verification expectations:
// Test required fields and sensitive metadata rejection.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package audit

import (
	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/tenant"
	"net/http"
)

// Correlate assigns an untrusted-header-independent UUID for every request.
func Correlate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := httpserver.RequestIDFromContext(r.Context())
		if !tenant.ValidID(id) {
			var err error
			id, err = tenant.NewID()
			if err != nil {
				tenant.WriteError(w, tenant.ErrUnavailable)
				return
			}
		}
		w.Header().Set("X-Request-ID", id)
		next.ServeHTTP(w, r.WithContext(tenant.WithCorrelationID(r.Context(), id)))
	})
}
func pointer(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// Event is the approved transactional identity audit boundary, without a second event model.
type Event = tenant.AuditEvent
