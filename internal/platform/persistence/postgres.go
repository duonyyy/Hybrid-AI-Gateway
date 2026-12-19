// FILE SPECIFICATION — L2 STANDARD
// Path: internal/platform/persistence/postgres.go
// Milestone: M0
// Owner: M0-T02
//
// Purpose / responsibilities:
// Initialize bounded pgx pool and context-aware transaction helpers.
//
// Boundaries / invariants:
// Separate app/migration roles; transaction-local tenant scope, no global tenant state.
//
// Dependency boundary:
// Standard library and approved infrastructure libraries only; no feature-layer dependencies.
//
// Verification expectations:
// Test real DB rollback, pool reuse, startup failure and role restrictions.
//
// Task requirement context: GW-M0-T02-R01, GW-M0-T02-R02, GW-M0-T02-R03
// Task prerequisites: M0-T01
// References: tasks/M0-FOUNDATION/M0-T02-DEPENDENCIES/TASK.md, docs/ARCHITECTURE.md, docs/CODING_STANDARDS.md, docs/SECURITY_MODEL.md, docs/DEPLOYMENT.md, docs/OBSERVABILITY.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package persistence

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrUnavailable = errors.New("database unavailable")
var ErrUnsafeRole = errors.New("unsafe application database role")
var ErrTenantContext = errors.New("valid tenant context required")

// Open owns a bounded application pool; it never returns driver errors which
// may include connection strings or SQL parameter values.
func Open(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	c, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, ErrUnavailable
	}
	c.MaxConns = 16
	c.MinConns = 0
	c.MaxConnLifetime = 30 * time.Minute
	c.MaxConnIdleTime = 5 * time.Minute
	c.ConnConfig.ConnectTimeout = 5 * time.Second
	c.ConnConfig.Tracer = nil
	c.ConnConfig.RuntimeParams["timezone"] = "UTC"
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	pool, err := pgxpool.NewWithConfig(ctx, c)
	if err != nil {
		return nil, ErrUnavailable
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, ErrUnavailable
	}
	if err = ValidateAppRole(ctx, pool); err != nil {
		pool.Close()
		return nil, err
	}
	return pool, nil
}

// ValidateAppRole rejects both direct elevation and membership permitting SET
// ROLE into a privileged identity role. Protected objects always have an owner
// distinct from the runtime login and its memberships.
func ValidateAppRole(ctx context.Context, pool *pgxpool.Pool) error {
	var safe bool
	err := pool.QueryRow(ctx, `SELECT
 pg_has_role(current_user,'hgw_app','USAGE')
 AND NOT EXISTS(SELECT FROM pg_roles r WHERE
  (r.rolsuper OR r.rolbypassrls OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication)
  AND pg_has_role(current_user,r.oid,'MEMBER'))
 AND NOT pg_has_role(current_user,'hgw_identity_owner','MEMBER')
 AND NOT pg_has_role(current_user,'hgw_identity_lookup','MEMBER')
 AND NOT pg_has_role(current_user,'hgw_identity_bootstrap','MEMBER')
 AND NOT has_schema_privilege(current_user,'identity','CREATE')
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname IN ('hgw_meta_owner','hgw_catalog_owner','hgw_governance_owner') AND pg_has_role(current_user,oid,'MEMBER'))
 AND NOT EXISTS(SELECT FROM pg_namespace WHERE nspname IN ('gateway_meta','catalog','routing','audit') AND has_schema_privilege(current_user,oid,'CREATE'))
 AND (NOT EXISTS(SELECT FROM pg_namespace WHERE nspname='gateway_meta') OR has_schema_privilege(current_user,'gateway_meta','USAGE'))
 AND NOT EXISTS(SELECT FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
  WHERE n.nspname IN ('identity','catalog','routing','audit') AND c.relkind='r' AND
  (pg_has_role(current_user,c.relowner,'MEMBER') OR NOT c.relrowsecurity OR NOT c.relforcerowsecurity))`).Scan(&safe)
	if err != nil {
		return ErrUnavailable
	}
	if !safe {
		return ErrUnsafeRole
	}
	return nil
}

// BeginTenant uses SET LOCAL via set_config(...,true). No session-level scope
// is ever retained on a pooled connection. The caller owns commit/rollback.
func BeginTenant(ctx context.Context, pool *pgxpool.Pool, id string) (pgx.Tx, error) {
	if len(id) != 36 {
		return nil, ErrTenantContext
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, ErrUnavailable
	}
	if _, err = tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", id); err != nil {
		Rollback(tx)
		return nil, ErrUnavailable
	}
	return tx, nil
}

func Rollback(tx pgx.Tx) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	// ErrTxClosed after successful commit is expected. Failed rollback causes pgx
	// to discard the connection; it cannot be returned with an open transaction.
	_ = tx.Rollback(ctx)
}
