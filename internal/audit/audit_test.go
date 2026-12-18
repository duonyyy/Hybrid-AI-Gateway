// FILE SPECIFICATION — L2 STANDARD
// Path: internal/audit/audit_test.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Verify audit event redaction and atomic scoped persistence.
//
// Boundaries / invariants:
// No fabricated audit success if mutation rolls back.
//
// Dependency boundary:
// Scoped identity and persistence contracts; transaction ownership belongs to the administrative use case.
//
// Verification expectations:
// Test rollback, scope and sensitive metadata.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package audit

import (
	"context"
	"hybrid-ai-gateway/internal/tenant"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCorrelationAndInputRejection(t *testing.T) {
	var got string
	h := Correlate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = tenant.CorrelationID(r.Context())
		w.WriteHeader(204)
	}))
	req := httptest.NewRequest("GET", "/", nil)
	req.Header.Set("X-Request-ID", "raw-secret")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, req)
	if !tenant.ValidID(got) || got != response.Header().Get("X-Request-ID") {
		t.Fatal("untrusted correlation retained")
	}
	if (Store{}).Record(context.Background(), nil, tenant.AuditEvent{Action: "raw secret"}) == nil {
		t.Fatal("invalid audit accepted")
	}
	for _, v := range []string{"secret://password", "prompt text", "response content"} {
		if validRef(v) {
			t.Fatal("sensitive free text accepted")
		}
	}
}
