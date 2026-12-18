// FILE SPECIFICATION — L2 STANDARD
// Path: internal/tenant/store.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Persist tenant/project entities with tenant-safe references and RLS.
//
// Boundaries / invariants:
// Do not allow missing tenant context to broaden queries.
//
// Dependency boundary:
// Scoped identity contracts and PostgreSQL persistence; no global tenant state.
//
// Verification expectations:
// Test real DB cross-tenant denial, FK and RLS.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package tenant

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/platform/persistence"
)

// AuditWriter is the M2-T03 integration boundary. Implementations may persist
// through this transaction. Events contain IDs and actions only, never tokens.
// Failure aborts the mutation. A durable audit implementation belongs to M2-T03.
type AuditEvent struct {
	OperationID     string `json:"operation_id"`
	ProjectID       string `json:"project_id,omitempty"`
	PreviousVersion string `json:"previous_version,omitempty"`
	NewVersion      string `json:"new_version,omitempty"`
	CorrelationID   string `json:"correlation_id"`
	TenantID        string `json:"tenant_id"`
	ActorKeyID      string `json:"actor_key_id"`
	Action          string `json:"action"`
	ResourceID      string `json:"resource_id"`
}
type AuditWriter interface {
	Record(context.Context, pgx.Tx, AuditEvent) error
}
type AuditFunc func(context.Context, pgx.Tx, AuditEvent) error

func (f AuditFunc) Record(ctx context.Context, tx pgx.Tx, e AuditEvent) error { return f(ctx, tx, e) }

type Store struct {
	pool  *pgxpool.Pool
	audit AuditWriter
}

func NewStore(pool *pgxpool.Pool, audit AuditWriter) (*Store, error) {
	if pool == nil || audit == nil {
		return nil, ErrInvalid
	}
	return &Store{pool: pool, audit: audit}, nil
}

// AuthorizedTx serializes mutations on the tenant row, then revalidates the
// key, epoch and scopes inside the same transaction. Nothing accepts a tenant
// from an HTTP header or body as authentication authority.
func (s *Store) AuthorizedTx(ctx context.Context, a AuthContext, scope, project, action, resource string, fn func(context.Context, pgx.Tx) error) error {
	return s.AuthorizedTxWithAudit(ctx, a, scope, project, action, resource, nil, fn)
}

// AuditDetails is evaluated after the mutation, before the mandatory audit insert.
// Version references contain UUIDs or decimal revisions only.
type AuditDetails struct{ ProjectID, PreviousVersion, NewVersion string }

func (s *Store) AuthorizedTxWithAudit(ctx context.Context, a AuthContext, scope, project, action, resource string, details func() AuditDetails, fn func(context.Context, pgx.Tx) error) error {
	if err := a.Require(scope, a.TenantID(), project); err != nil {
		return err
	}
	op, err := NewID()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := persistence.BeginTenant(ctx, s.pool, a.TenantID())
	if err != nil {
		return ErrUnavailable
	}
	defer persistence.Rollback(tx)
	var epoch int64
	var active bool
	err = tx.QueryRow(ctx, "SELECT active,revocation_epoch FROM identity.tenants WHERE id=$1 FOR UPDATE", a.TenantID()).Scan(&active, &epoch)
	if err != nil {
		return databaseError(err)
	}
	if !active || epoch != a.RevocationEpoch() {
		return ErrUnauthenticated
	}
	var actualScopes []string
	var actualProject *string
	var valid bool
	err = tx.QueryRow(ctx, `SELECT scopes,project_id,revoked_at IS NULL AND (expires_at IS NULL OR expires_at>clock_timestamp())
 FROM identity.api_keys WHERE tenant_id=$1 AND id=$2`, a.TenantID(), a.KeyID()).Scan(&actualScopes, &actualProject, &valid)
	if err != nil {
		return databaseError(err)
	}
	p := ""
	if actualProject != nil {
		p = *actualProject
	}
	if !valid || p != a.ProjectID() || !slices.Equal(actualScopes, a.Scopes()) {
		return ErrUnauthenticated
	}
	if p != "" {
		if err = tx.QueryRow(ctx, "SELECT active FROM identity.projects WHERE tenant_id=$1 AND id=$2", a.TenantID(), p).Scan(&valid); err != nil {
			return databaseError(err)
		}
		if !valid {
			return ErrUnauthenticated
		}
	}
	if err = fn(ctx, tx); err != nil {
		return err
	}
	var nextEpoch int64
	if err = tx.QueryRow(ctx, "SELECT revocation_epoch FROM identity.tenants WHERE id=$1", a.TenantID()).Scan(&nextEpoch); err != nil {
		return ErrUnavailable
	}
	d := AuditDetails{ProjectID: project, PreviousVersion: strconv.FormatInt(epoch, 10), NewVersion: strconv.FormatInt(nextEpoch, 10)}
	if details != nil {
		d = details()
	} else {
		if strings.HasPrefix(action, "project.") {
			d.ProjectID = resource
		}
		if strings.HasPrefix(action, "key.") {
			var targetProject *string
			if err = tx.QueryRow(ctx, "SELECT project_id FROM identity.api_keys WHERE tenant_id=$1 AND id=$2", a.TenantID(), resource).Scan(&targetProject); err != nil {
				return ErrUnavailable
			}
			if targetProject != nil {
				d.ProjectID = *targetProject
			}
		}
	}
	event := AuditEvent{OperationID: op, TenantID: a.TenantID(), ActorKeyID: a.KeyID(), Action: action, ResourceID: resource, ProjectID: d.ProjectID, PreviousVersion: d.PreviousVersion, NewVersion: d.NewVersion, CorrelationID: CorrelationID(ctx)}
	if event.CorrelationID == "" {
		event.CorrelationID = op
	}
	if err = s.audit.Record(ctx, tx, event); err != nil {
		return ErrUnavailable
	}
	if _, err = tx.Exec(ctx, `INSERT INTO identity.mutation_commits(tenant_id,operation_id,action,resource_id) VALUES($1,$2,$3,$4)`, a.TenantID(), op, action, resource); err != nil {
		return ErrUnavailable
	}
	if err = tx.Commit(ctx); err == nil {
		return nil
	}
	// Server-declared integrity/transaction rollback errors are definitive.
	// Connection loss or transport errors still require durable readback below.
	var aborted *pgconn.PgError
	if errors.As(err, &aborted) && (strings.HasPrefix(aborted.Code, "23") || aborted.Code == "40001" || aborted.Code == "40P01" || aborted.Code == "25P02") {
		return ErrUnavailable
	}
	// Commit failure is not rollback evidence. Resolve only by a unique marker
	// using an independent bounded context. Never automatically replay a write.
	readCtx, readCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer readCancel()
	readTx, readErr := persistence.BeginTenant(readCtx, s.pool, a.TenantID())
	if readErr != nil {
		return &UnknownOutcome{TenantID: a.TenantID(), OperationID: op, ResourceID: resource}
	}
	defer persistence.Rollback(readTx)
	var gotAction, gotResource string
	if readErr = readTx.QueryRow(readCtx, "SELECT action,resource_id FROM identity.mutation_commits WHERE tenant_id=$1 AND operation_id=$2", a.TenantID(), op).Scan(&gotAction, &gotResource); readErr == nil && gotAction == action && gotResource == resource {
		return nil
	}
	return &UnknownOutcome{TenantID: a.TenantID(), OperationID: op, ResourceID: resource}
}

func databaseError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return ErrUnavailable
}

// Read uses a tenant shared lock so revocation/project deactivation cannot
// race the authorization decision within a management read transaction.
func (s *Store) Read(ctx context.Context, a AuthContext, scope string, fn func(context.Context, pgx.Tx) error) error {
	if err := a.Require(scope, a.TenantID(), a.ProjectID()); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	tx, err := persistence.BeginTenant(ctx, s.pool, a.TenantID())
	if err != nil {
		return ErrUnavailable
	}
	defer persistence.Rollback(tx)
	var epoch int64
	var active bool
	if err = tx.QueryRow(ctx, "SELECT active,revocation_epoch FROM identity.tenants WHERE id=$1 FOR SHARE", a.TenantID()).Scan(&active, &epoch); err != nil {
		return databaseError(err)
	}
	if !active || epoch != a.RevocationEpoch() {
		return ErrUnauthenticated
	}
	var project *string
	var scopes []string
	var valid bool
	err = tx.QueryRow(ctx, `SELECT k.project_id,k.scopes,k.revoked_at IS NULL AND (k.expires_at IS NULL OR k.expires_at>clock_timestamp()) AND
 (k.project_id IS NULL OR EXISTS(SELECT FROM identity.projects p WHERE p.tenant_id=k.tenant_id AND p.id=k.project_id AND p.active))
 FROM identity.api_keys k WHERE k.tenant_id=$1 AND k.id=$2`, a.TenantID(), a.KeyID()).Scan(&project, &scopes, &valid)
	if err != nil {
		return databaseError(err)
	}
	p := ""
	if project != nil {
		p = *project
	}
	if !valid || p != a.ProjectID() || !slices.Equal(scopes, a.Scopes()) {
		return ErrUnauthenticated
	}
	return fn(ctx, tx)
}

// Correlation IDs are server-generated UUIDs; client-supplied free text is not retained.
type correlationKey struct{}

func WithCorrelationID(ctx context.Context, id string) context.Context {
	if !ValidID(id) {
		return ctx
	}
	return context.WithValue(ctx, correlationKey{}, id)
}
func CorrelationID(ctx context.Context) string {
	v, _ := ctx.Value(correlationKey{}).(string)
	return v
}
