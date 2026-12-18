// FILE SPECIFICATION — L2 STANDARD
// Path: internal/audit/store.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Persist audit events within approved administrative transaction boundaries.
//
// Boundaries / invariants:
// No independent silent success when mutation rolls back.
//
// Dependency boundary:
// Scoped identity and persistence contracts; transaction ownership belongs to the administrative use case.
//
// Verification expectations:
// Test rollback, tenant scope and durable readback.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package audit

import (
	"context"
	"github.com/jackc/pgx/v5"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
	"net/http"
	"regexp"
)

type Store struct{}

var action = regexp.MustCompile(`^[a-z][a-z._]{1,79}$`)
var revision = regexp.MustCompile(`^[0-9]{1,19}$`)

func validRef(v string) bool { return v == "" || tenant.ValidID(v) || revision.MatchString(v) }
func (Store) Record(ctx context.Context, tx pgx.Tx, e tenant.AuditEvent) error {
	if tx == nil || !tenant.ValidID(e.TenantID) || !tenant.ValidID(e.ActorKeyID) || !tenant.ValidID(e.OperationID) || !tenant.ValidID(e.ResourceID) || !tenant.ValidID(e.CorrelationID) || e.ProjectID != "" && !tenant.ValidID(e.ProjectID) || !action.MatchString(e.Action) || !validRef(e.PreviousVersion) || !validRef(e.NewVersion) {
		return tenant.ErrInvalid
	}
	if err := db.New(tx).InsertAuditEvent(ctx, db.InsertAuditEventParams{TenantID: e.TenantID, OperationID: e.OperationID, ActorKeyID: e.ActorKeyID, ProjectID: pointer(e.ProjectID), Action: e.Action, ResourceID: e.ResourceID, PreviousVersion: e.PreviousVersion, NewVersion: e.NewVersion, CorrelationID: e.CorrelationID}); err != nil {
		return tenant.ErrUnavailable
	}
	return nil
}

// List exposes bounded identifier-only history under live scoped authorization.
func List(ctx context.Context, ts *tenant.Store, a tenant.AuthContext, after string) ([]db.ListAuditEventsRow, error) {
	if after != "" && !tenant.ValidID(after) {
		return nil, tenant.ErrInvalid
	}
	if after == "" {
		after = "00000000-0000-0000-0000-000000000000"
	}
	var out []db.ListAuditEventsRow
	err := ts.Read(ctx, a, tenant.ScopeAuditRead, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		out, err = db.New(tx).ListAuditEvents(ctx, db.ListAuditEventsParams{TenantID: a.TenantID(), ProjectID: pointer(a.ProjectID()), AfterID: after})
		if err != nil {
			return tenant.ErrUnavailable
		}
		return nil
	})
	return out, err
}
func Register(mux *http.ServeMux, ts *tenant.Store) {
	mux.HandleFunc("GET /admin/v1/audit", func(w http.ResponseWriter, r *http.Request) {
		a, err := tenant.FromContext(r.Context())
		if err != nil {
			tenant.WriteError(w, err)
			return
		}
		out, err := List(r.Context(), ts, a, r.URL.Query().Get("after"))
		if err != nil {
			tenant.WriteError(w, err)
			return
		}
		tenant.WriteJSON(w, 200, map[string]any{"data": out, "limit": 100})
	})
}
