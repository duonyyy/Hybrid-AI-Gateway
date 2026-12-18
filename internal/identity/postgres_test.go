//go:build integration

package identity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
	"hybrid-ai-gateway/migrations"
)

type pgFixture struct {
	admin, app, boot *pgxpool.Pool
	appDSN           string
	tenants          *tenant.Store
	keys             *Store
	auth             *Authenticator
	auditFail        atomic.Bool
	events           atomic.Int64
}

func newPGFixture(t *testing.T) *pgFixture {
	t.Helper()
	dsn := os.Getenv("M2_TEST_ADMIN_DSN")
	if dsn == "" {
		t.Fatal("M2_TEST_ADMIN_DSN is required for real PostgreSQL verification")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	id, _ := tenant.NewID()
	suffix := strings.ReplaceAll(id, "-", "")[:12]
	name := "m2_" + suffix
	appRole := "m2_app_" + suffix
	bootRole := "m2_boot_" + suffix
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	adminDB, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal("migration up:", err)
	}
	for _, query := range []string{
		"CREATE ROLE " + pgx.Identifier{appRole}.Sanitize() + " LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION",
		"CREATE ROLE " + pgx.Identifier{bootRole}.Sanitize() + " LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION",
		"GRANT hgw_app TO " + pgx.Identifier{appRole}.Sanitize(),
		"GRANT hgw_identity_bootstrap TO " + pgx.Identifier{bootRole}.Sanitize(),
	} {
		if _, err = adminDB.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
	}
	appCfg := cfg.Copy()
	appCfg.ConnConfig.User = appRole
	appCfg.ConnConfig.Password = ""
	appCfg.MaxConns = 2
	app, err := pgxpool.NewWithConfig(ctx, appCfg)
	if err != nil {
		t.Fatal(err)
	}
	bootCfg := cfg.Copy()
	bootCfg.ConnConfig.User = bootRole
	bootCfg.ConnConfig.Password = ""
	boot, err := pgxpool.NewWithConfig(ctx, bootCfg)
	if err != nil {
		t.Fatal(err)
	}
	appURL, _ := url.Parse(dsn)
	appURL.Path = "/" + name
	appURL.User = url.User(appRole)
	f := &pgFixture{admin: adminDB, app: app, boot: boot, appDSN: appURL.String()}
	f.tenants, err = tenant.NewStore(app, tenant.AuditFunc(func(ctx context.Context, tx pgx.Tx, e tenant.AuditEvent) error {
		if f.auditFail.Load() {
			return fmt.Errorf("private test failure")
		}
		f.events.Add(1)
		return nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	f.keys, err = NewStore(app, f.tenants)
	if err != nil {
		t.Fatal(err)
	}
	f.auth, err = NewAuthenticator(f.keys)
	if err != nil {
		t.Fatal(err)
	}
	if err = persistence.ValidateAppRole(ctx, app); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		app.Close()
		boot.Close()
		adminDB.Close()
		sqlDB.Close()
		cleanup, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, _ = admin.Exec(cleanup, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)")
		_, _ = admin.Exec(cleanup, "DROP ROLE "+pgx.Identifier{appRole}.Sanitize())
		_, _ = admin.Exec(cleanup, "DROP ROLE "+pgx.Identifier{bootRole}.Sanitize())
		admin.Close()
	})
	return f
}
func (f *pgFixture) principal(t *testing.T) (tenant.AuthContext, Secret) {
	t.Helper()
	_, _, secret, err := Provision(context.Background(), f.boot, "Test Tenant")
	if err != nil {
		t.Fatal("bootstrap:", err)
	}
	a, err := f.auth.Authenticate(context.Background(), secret.Reveal())
	if err != nil {
		t.Fatal("authenticate:", err)
	}
	return a, secret
}
func mustError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected denial")
	}
}

func TestPostgresIdentity(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	t.Run("issuance_ownership_rotation_revocation", func(t *testing.T) {
		a, secret := f.principal(t)
		project, err := f.tenants.CreateProject(ctx, a, "First project")
		if err != nil {
			t.Fatal(err)
		}
		expires := time.Now().Add(time.Hour)
		key, keySecret, err := f.keys.Issue(ctx, a, IssueRequest{ProjectID: project.ID, Scopes: []string{tenant.ScopeRead, tenant.ScopeInference}, ExpiresAt: &expires})
		if err != nil {
			t.Fatal(err)
		}
		decision, err := f.auth.Authenticate(ctx, keySecret.Reveal())
		if err != nil || decision.TenantID() != a.TenantID() || decision.ProjectID() != project.ID || decision.KeyID() != key.ID {
			t.Fatal("ownership mismatch", err)
		}
		var verifier []byte
		if err = f.admin.QueryRow(ctx, "SELECT verifier FROM identity.api_keys WHERE id=$1", key.ID).Scan(&verifier); err != nil {
			t.Fatal(err)
		}
		if len(verifier) != 32 || strings.Contains(string(verifier), keySecret.Reveal()) {
			t.Fatal("stored credential")
		}
		_, rotated, err := f.keys.Rotate(ctx, a, key.ID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.auth.Authenticate(ctx, keySecret.Reveal())
		mustError(t, err)
		mustError(t, f.auth.Revalidate(ctx, decision))
		mustError(t, f.auth.Revalidate(ctx, a))
		a, err = f.auth.Authenticate(ctx, secret.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		fresh, err := f.auth.Authenticate(ctx, rotated.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		if err = f.keys.Revoke(ctx, a, fresh.KeyID()); err != nil {
			t.Fatal(err)
		}
		_, err = f.auth.Authenticate(ctx, rotated.Reveal())
		mustError(t, err)
	})

	t.Run("tenant_and_project_lifecycle", func(t *testing.T) {
		a, root := f.principal(t)
		p, err := f.tenants.CreateProject(ctx, a, "Lifecycle")
		if err != nil {
			t.Fatal(err)
		}
		_, raw, err := f.keys.Issue(ctx, a, IssueRequest{ProjectID: p.ID, Scopes: []string{tenant.ScopeRead}})
		if err != nil {
			t.Fatal(err)
		}
		decision, err := f.auth.Authenticate(ctx, raw.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = f.tenants.UpdateProject(ctx, a, p.ID, p.Name, false); err != nil {
			t.Fatal(err)
		}
		_, err = f.auth.Authenticate(ctx, raw.Reveal())
		mustError(t, err)
		mustError(t, f.auth.Revalidate(ctx, decision))
		a, err = f.auth.Authenticate(ctx, root.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		updated, err := f.tenants.Update(ctx, a, "Renamed", true)
		if err != nil || updated.Name != "Renamed" {
			t.Fatal("rename", err)
		}
		if _, err = f.tenants.Update(ctx, a, "Renamed", false); err != nil {
			t.Fatal(err)
		}
		_, err = f.auth.Authenticate(ctx, root.Reveal())
		mustError(t, err)
	})
	t.Run("wrong_verifier_and_unknown_key_fail_closed", func(t *testing.T) {
		_, root := f.principal(t)
		other, _, _, err := generateKey()
		if err != nil {
			t.Fatal(err)
		}
		wrong := root.Reveal()[:42] + other.Reveal()[42:]
		if _, err = f.auth.Authenticate(ctx, wrong); !errors.Is(err, tenant.ErrUnauthenticated) {
			t.Fatal("wrong verifier accepted", err)
		}
		if _, err = f.auth.Authenticate(ctx, other.Reveal()); !errors.Is(err, tenant.ErrUnauthenticated) {
			t.Fatal("unknown key accepted", err)
		}
	})
	t.Run("scopes_project_boundary_and_cross_tenant", func(t *testing.T) {
		a, _ := f.principal(t)
		b, _ := f.principal(t)
		p, err := f.tenants.CreateProject(ctx, a, "A")
		if err != nil {
			t.Fatal(err)
		}
		other, err := f.tenants.CreateProject(ctx, a, "Other")
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = f.keys.Issue(ctx, b, IssueRequest{ProjectID: p.ID, Scopes: []string{tenant.ScopeRead}})
		mustError(t, err)
		_, restricted, err := f.keys.Issue(ctx, a, IssueRequest{ProjectID: p.ID, Scopes: []string{tenant.ScopeRead, tenant.ScopeKeysWrite, tenant.ScopeProjectsWrite}})
		if err != nil {
			t.Fatal(err)
		}
		limited, err := f.auth.Authenticate(ctx, restricted.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		_, err = f.tenants.CreateProject(ctx, limited, "Sibling")
		mustError(t, err)
		_, err = f.tenants.UpdateProject(ctx, limited, other.ID, "escape", true)
		mustError(t, err)
		_, _, err = f.keys.Issue(ctx, limited, IssueRequest{Scopes: []string{tenant.ScopeRead}})
		mustError(t, err)
		_, _, err = f.keys.Issue(ctx, limited, IssueRequest{ProjectID: p.ID, Scopes: []string{tenant.ScopeTenantWrite}})
		mustError(t, err)
		projects, err := f.tenants.ListProjects(ctx, limited)
		if err != nil || len(projects) != 1 || projects[0].ID != p.ID {
			t.Fatal("project list leak", err)
		}
		_, err = f.tenants.UpdateProject(ctx, b, p.ID, "cross tenant", false)
		mustError(t, err)
		_, _, _, err = Provision(ctx, f.app, "unauthorized bootstrap")
		mustError(t, err)
	})
	t.Run("expiration_and_delegation", func(t *testing.T) {
		a, _ := f.principal(t)
		expired := time.Now().Add(-time.Minute)
		_, _, err := f.keys.Issue(ctx, a, IssueRequest{Scopes: []string{tenant.ScopeRead}, ExpiresAt: &expired})
		mustError(t, err)
		expiry := time.Now().Add(250 * time.Millisecond)
		_, raw, err := f.keys.Issue(ctx, a, IssueRequest{Scopes: []string{tenant.ScopeRead, tenant.ScopeKeysWrite}, ExpiresAt: &expiry})
		if err != nil {
			t.Fatal(err)
		}
		decision, err := f.auth.Authenticate(ctx, raw.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		_, _, err = f.keys.Issue(ctx, decision, IssueRequest{Scopes: []string{tenant.ScopeRead}})
		mustError(t, err)
		time.Sleep(300 * time.Millisecond)
		_, err = f.auth.Authenticate(ctx, raw.Reveal())
		mustError(t, err)
		mustError(t, f.auth.Revalidate(ctx, decision))
	})
	t.Run("rls_missing_invalid_context_and_composite_fk", func(t *testing.T) {
		a, _ := f.principal(t)
		b, _ := f.principal(t)
		p, err := f.tenants.CreateProject(ctx, b, "Foreign")
		if err != nil {
			t.Fatal(err)
		}
		for _, table := range []string{"tenants", "projects", "api_keys", "mutation_commits"} {
			var count int
			if err = f.app.QueryRow(ctx, "SELECT count(*) FROM identity."+table).Scan(&count); err != nil || count != 0 {
				t.Fatal("missing context read", table, count, err)
			}
		}
		tx, err := persistence.BeginTenant(ctx, f.app, a.TenantID())
		if err != nil {
			t.Fatal(err)
		}
		var count int
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM identity.tenants WHERE id=$1", b.TenantID()).Scan(&count); err != nil || count != 0 {
			t.Fatal("cross tenant read", err)
		}

		for _, table := range []string{"projects", "api_keys", "mutation_commits"} {
			if err = tx.QueryRow(ctx, "SELECT count(*) FROM identity."+table+" WHERE tenant_id=$1", b.TenantID()).Scan(&count); err != nil || count != 0 {
				t.Fatal("cross tenant table read", table, err)
			}
		}
		tag, err := tx.Exec(ctx, "UPDATE identity.tenants SET name='forbidden' WHERE id=$1", b.TenantID())
		if err != nil || tag.RowsAffected() != 0 {
			t.Fatal("cross tenant update", err)
		}
		if _, err = tx.Exec(ctx, "INSERT INTO identity.projects(tenant_id,id,name) VALUES($1,$2,'forbidden')", b.TenantID(), p.ID); err == nil {
			t.Fatal("cross tenant insert")
		}
		persistence.Rollback(tx)
		tx, err = persistence.BeginTenant(ctx, f.app, a.TenantID())
		if err != nil {
			t.Fatal(err)
		}
		id, _ := tenant.NewID()
		_, err = tx.Exec(ctx, "INSERT INTO identity.api_keys(id,tenant_id,project_id,verifier,scopes) VALUES($1,$2,$3,$4,$5)", id, a.TenantID(), p.ID, make([]byte, 32), []string{tenant.ScopeRead})
		var pgerr *pgconn.PgError
		if !errors.As(err, &pgerr) || pgerr.Code != "23503" {
			t.Fatal("composite FK not enforced", err)
		}
		persistence.Rollback(tx)
		tx, err = f.app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, "SELECT set_config('app.tenant_id','invalid',true)")
		if err != nil {
			t.Fatal(err)
		}
		err = tx.QueryRow(ctx, "SELECT count(*) FROM identity.tenants").Scan(&count)
		mustError(t, err)
		persistence.Rollback(tx)
		tx, err = f.app.Begin(ctx)
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, "SELECT set_config('app.tenant_id','',true)")
		if err != nil {
			t.Fatal(err)
		}
		if err = tx.QueryRow(ctx, "SELECT count(*) FROM identity.tenants").Scan(&count); err != nil || count != 0 {
			t.Fatal("empty tenant context", err)
		}
		persistence.Rollback(tx)
	})
	t.Run("role_restrictions", func(t *testing.T) {
		if err := persistence.ValidateAppRole(ctx, f.app); err != nil {
			t.Fatal(err)
		}
		mustError(t, persistence.ValidateAppRole(ctx, f.admin))
		for _, query := range []string{
			"ALTER TABLE identity.tenants DISABLE ROW LEVEL SECURITY",
			"ALTER POLICY tenant_scope ON identity.tenants USING(true)",
			"ALTER ROLE hgw_app BYPASSRLS",
			"SET ROLE hgw_identity_owner",
			"SET ROLE hgw_identity_lookup",
			"SET ROLE hgw_identity_bootstrap",
			"CREATE ROLE attacker",
			"CREATE TABLE identity.attacker(id int)",
			"UPDATE identity.tenants SET revocation_epoch=0",
		} {
			_, err := f.app.Exec(ctx, query)
			if err == nil {
				t.Fatal("role escalation accepted", query)
			}
		}
		var unsafe int
		if err := f.admin.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
   WHERE n.nspname='identity' AND c.relkind='r' AND (NOT c.relrowsecurity OR NOT c.relforcerowsecurity OR pg_has_role('hgw_app',c.relowner,'MEMBER'))`).Scan(&unsafe); err != nil || unsafe != 0 {
			t.Fatal("unsafe RLS configuration", err)
		}
	})
	t.Run("concurrent_transactions_and_pool_context", func(t *testing.T) {
		a, _ := f.principal(t)
		b, _ := f.principal(t)
		var wg sync.WaitGroup
		errs := make(chan error, 32)
		for i := range 32 {
			wg.Add(1)
			go func(i int) {
				defer wg.Done()
				principal := a
				if i%2 == 1 {
					principal = b
				}
				tx, err := persistence.BeginTenant(ctx, f.app, principal.TenantID())
				if err != nil {
					errs <- err
					return
				}
				defer persistence.Rollback(tx)
				var id string
				err = tx.QueryRow(ctx, "SELECT id FROM identity.tenants").Scan(&id)
				if err != nil || id != principal.TenantID() {
					errs <- fmt.Errorf("tenant context isolation failed")
					return
				}
				if i%2 == 0 {
					err = tx.Commit(ctx)
					if err != nil {
						errs <- err
					}
				}
			}(i)
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Error(err)
		}
		for range 4 {
			var setting *string
			if err := f.app.QueryRow(ctx, "SELECT NULLIF(current_setting('app.tenant_id',true),'')").Scan(&setting); err != nil || setting != nil {
				t.Fatal("pool leaked tenant context", err)
			}
		}
	})
	t.Run("concurrent_rotation_and_revocation", func(t *testing.T) {
		a, root := f.principal(t)
		k, old, err := f.keys.Issue(ctx, a, IssueRequest{Scopes: []string{tenant.ScopeRead}})
		if err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		var rotations atomic.Int64
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				_, _, err := f.keys.Rotate(ctx, a, k.ID)
				if err == nil {
					rotations.Add(1)
				}
			}()
		}
		wg.Add(1)
		go func() { defer wg.Done(); <-start; _ = f.keys.Revoke(ctx, a, k.ID) }()
		close(start)
		wg.Wait()
		if rotations.Load() > 1 {
			t.Fatal("duplicate rotation succeeded")
		}
		_, err = f.auth.Authenticate(ctx, old.Reveal())
		mustError(t, err)
		a, err = f.auth.Authenticate(ctx, root.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		var active int
		if err = f.admin.QueryRow(ctx, "SELECT count(*) FROM identity.api_keys WHERE tenant_id=$1 AND id<>$2 AND revoked_at IS NULL", a.TenantID(), a.KeyID()).Scan(&active); err != nil || active > 1 {
			t.Fatal("rotation race", err)
		}
	})
	t.Run("audit_failure_rolls_back", func(t *testing.T) {
		a, _ := f.principal(t)
		f.auditFail.Store(true)
		_, err := f.tenants.CreateProject(ctx, a, "rolled back")
		mustError(t, err)
		f.auditFail.Store(false)
		projects, err := f.tenants.ListProjects(ctx, a)
		if err != nil || len(projects) != 0 {
			t.Fatal("audit failure committed", err)
		}
	})

	t.Run("key_rotation_audit_failure_has_no_secret_or_partial_commit", func(t *testing.T) {
		a, _ := f.principal(t)
		key, raw, err := f.keys.Issue(ctx, a, IssueRequest{Scopes: []string{tenant.ScopeRead}})
		if err != nil {
			t.Fatal(err)
		}
		f.auditFail.Store(true)
		rotated, secret, err := f.keys.Rotate(ctx, a, key.ID)
		f.auditFail.Store(false)
		if err == nil || rotated.ID != "" || secret.Reveal() != "" {
			t.Fatal("failed mutation disclosed credential")
		}
		if _, err = f.auth.Authenticate(ctx, raw.Reveal()); err != nil {
			t.Fatal("failed rotation revoked old key", err)
		}
	})
	t.Run("http_auth_and_redaction", func(t *testing.T) {
		a, root := f.principal(t)
		kh, _ := NewHandler(f.keys)
		th, _ := tenant.NewHandler(f.tenants)
		mux := http.NewServeMux()
		kh.Register(mux)
		th.Register(mux)
		handler := f.auth.Middleware(mux)
		request := func(method, path, body, token string) *httptest.ResponseRecorder {
			r := httptest.NewRequest(method, path, strings.NewReader(body))
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, r)
			return w
		}
		if w := request("GET", "/admin/v1/api-keys", "", ""); w.Code != 401 {
			t.Fatal(w.Code)
		}
		w := request("POST", "/admin/v1/api-keys", `{"scopes":["identity:read"]}`, root.Reveal())
		if w.Code != 201 || w.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("issue HTTP", w.Code)
		}
		var response struct {
			Key    Key    `json:"key"`
			Secret string `json:"secret"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil || response.Secret == "" {
			t.Fatal("issuance response", err)
		}
		w = request("GET", "/admin/v1/api-keys", "", root.Reveal())
		if w.Code != 200 || strings.Contains(w.Body.String(), response.Secret) || strings.Contains(w.Body.String(), "verifier") {
			t.Fatal("administrative credential leak")
		}
		w = request("POST", "/admin/v1/projects", `{"name":"denied"}`, response.Secret)
		if w.Code != 403 {
			t.Fatal("scope denial", w.Code)
		}
		w = request("POST", "/admin/v1/projects", `{"name":"bad","tenant_id":"`+a.TenantID()+`"}`, root.Reveal())
		if w.Code != 400 {
			t.Fatal("client tenant override")
		}
		duplicate := httptest.NewRequest("GET", "/admin/v1/api-keys", nil)
		duplicate.Header.Add("Authorization", "Bearer "+root.Reveal())
		duplicate.Header.Add("Authorization", "Bearer "+root.Reveal())
		out := httptest.NewRecorder()
		handler.ServeHTTP(out, duplicate)
		if out.Code != 401 {
			t.Fatal("duplicate authorization accepted")
		}
	})
	t.Run("database_unavailable_and_cache_not_authoritative", func(t *testing.T) {
		a, raw := f.principal(t)
		config, err := pgxpool.ParseConfig(f.appDSN)
		if err != nil {
			t.Fatal(err)
		}
		dead, err := pgxpool.NewWithConfig(ctx, config)
		if err != nil {
			t.Fatal(err)
		}
		ts, _ := tenant.NewStore(dead, tenant.AuditFunc(func(context.Context, pgx.Tx, tenant.AuditEvent) error { return nil }))
		ks, _ := NewStore(dead, ts)
		auth, _ := NewAuthenticator(ks)
		dead.Close()
		_, err = auth.Authenticate(ctx, raw.Reveal())
		if !errors.Is(err, tenant.ErrUnavailable) {
			t.Fatal("database failure opened authentication", err)
		}
		if err = auth.Revalidate(ctx, a); !errors.Is(err, tenant.ErrUnavailable) {
			t.Fatal("stale cached context accepted", err)
		}
	})
}

func TestIdentityMigrationDownAndUp(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	sqlDB := stdlib.OpenDB(*f.admin.Config().ConnConfig)
	defer sqlDB.Close()
	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = provider.DownTo(ctx, 0); err != nil {
		t.Fatal("migration down", err)
	}
	var relation *string
	if err = f.admin.QueryRow(ctx, "SELECT to_regclass('identity.tenants')::text").Scan(&relation); err != nil || relation != nil {
		t.Fatal("schema retained", err)
	}
	if _, err = provider.Up(ctx); err != nil {
		t.Fatal("migration up after down", err)
	}
	if err = persistence.ValidateAppRole(ctx, f.app); err != nil {
		t.Fatal("role safety after migration cycle", err)
	}
}
