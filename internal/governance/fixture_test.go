//go:build integration

package governance

import (
	"context"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"hybrid-ai-gateway/internal/audit"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
	"hybrid-ai-gateway/migrations"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type catalogFixture struct {
	admin, app, boot *pgxpool.Pool
	appDSN           string
	tenants          *tenant.Store
	keys             *identity.Store
	auth             *identity.Authenticator
	auditFail        atomic.Bool
	events           atomic.Int64
}

func newCatalogFixture(t *testing.T) *catalogFixture {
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
	name := "m2c_" + suffix
	appRole := "m2c_app_" + suffix
	bootRole := "m2c_boot_" + suffix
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
	f := &catalogFixture{admin: adminDB, app: app, boot: boot, appDSN: appURL.String()}
	f.tenants, err = tenant.NewStore(app, tenant.AuditFunc(func(ctx context.Context, tx pgx.Tx, e tenant.AuditEvent) error {
		if f.auditFail.Load() {
			return tenant.ErrUnavailable
		}
		f.events.Add(1)
		return (audit.Store{}).Record(ctx, tx, e)
	}))
	if err != nil {
		t.Fatal(err)
	}
	f.keys, err = identity.NewStore(app, f.tenants)
	if err != nil {
		t.Fatal(err)
	}
	f.auth, err = identity.NewAuthenticator(f.keys)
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
func (f *catalogFixture) principal(t *testing.T) (tenant.AuthContext, identity.Secret) {
	t.Helper()
	_, _, secret, err := identity.Provision(context.Background(), f.boot, "Test Tenant")
	if err != nil {
		t.Fatal("bootstrap:", err)
	}
	a, err := f.auth.Authenticate(context.Background(), secret.Reveal())
	if err != nil {
		t.Fatal("authenticate:", err)
	}
	return a, secret
}
