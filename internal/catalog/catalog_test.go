//go:build integration

package catalog

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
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
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
	"hybrid-ai-gateway/migrations"
	db "hybrid-ai-gateway/queries/catalog/db"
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
			return fmt.Errorf("private test failure")
		}
		f.events.Add(1)
		return nil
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
func mustError(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("expected denial")
	}
}

func catalogStore(t *testing.T, f *catalogFixture, rules []Rule, dns DNSResolver, roots *x509.CertPool) *Store {
	t.Helper()
	prefixes := []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32"), netip.MustParsePrefix("::1/128")}
	egress, err := NewCIDREgress(prefixes)
	if err != nil {
		t.Fatal(err)
	}
	security, err := NewSecurity(rules, dns, egress, roots)
	if err != nil {
		t.Fatal(err)
	}
	store, err := NewStore(f.tenants, security)
	if err != nil {
		t.Fatal(err)
	}
	if err = CheckDatabase(context.Background(), f.app); err != nil {
		t.Fatal(err)
	}
	return store
}

type registered struct {
	provider   Provider
	credential CredentialReference
	model      Model
	version    ModelVersion
	endpoint   Endpoint
	pricing    Pricing
	store      *Store
}

func registerFixture(t *testing.T, f *catalogFixture, a tenant.AuthContext, base string, project string) *registered {
	t.Helper()
	ctx := context.Background()
	rule := Rule{ID: "fixture", TenantID: a.TenantID(), Kind: VLLM, BaseURL: base, Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, AllowLoopback: true}
	store := catalogStore(t, f, []Rule{rule}, nil, nil)
	p, err := store.CreateProvider(ctx, a, "Local provider", VLLM)
	if err != nil {
		t.Fatal("provider", err)
	}
	ref, err := store.CreateCredential(ctx, a, p.ID, "secret://"+a.TenantID()+"/"+p.ID+"/version1")
	if err != nil {
		t.Fatal("credential", err)
	}
	m, err := store.CreateModel(ctx, a, Model{ProviderID: p.ID, ProjectID: project, Name: "Registered model", Capabilities: caps(), Visible: true})
	if err != nil {
		t.Fatal("model", err)
	}
	v, err := store.CreateVersion(ctx, a, ModelVersion{ModelID: m.ID, Version: "v1", UpstreamModel: "upstream-name", Capabilities: caps(), UsageReporting: UsageOptional})
	if err != nil {
		t.Fatal("version", err)
	}
	e, err := store.CreateEndpoint(ctx, a, Endpoint{VersionID: v.ID, CredentialID: ref.ID, BaseURL: base, PolicyID: rule.ID, Region: "local", CapacityDomain: "fixture", Capabilities: caps(), UsageReporting: UsageOptional})
	if err != nil {
		t.Fatal("endpoint", err)
	}
	price, err := store.CreatePricing(ctx, a, Pricing{VersionID: v.ID, Version: 1, Currency: "USD", UnitTokens: 1_000_000, InputMicros: 9_007_199_254_740_993, OutputMicros: 10, EffectiveFrom: time.Now().UTC()})
	if err != nil {
		t.Fatal("pricing", err)
	}
	return &registered{p, ref, m, v, e, price, store}
}
func TestPostgresCatalog(t *testing.T) {
	f := newCatalogFixture(t)
	ctx := context.Background()
	t.Run("registration_visibility_exact_money_and_history", func(t *testing.T) {
		a, _ := f.principal(t)
		r := registerFixture(t, f, a, "http://127.0.0.1:8000/v1", "")
		models, _, err := r.store.ListVisible(ctx, a, "")
		if err != nil || len(models) != 1 || models[0].ID != r.model.ID {
			t.Fatal("visible model", err)
		}
		p2, err := r.store.CreatePricing(ctx, a, Pricing{VersionID: r.version.ID, Version: 2, Currency: "USD", UnitTokens: 1_000_000, InputMicros: 200, OutputMicros: 300, EffectiveFrom: time.Now().Add(time.Hour)})
		if err != nil || p2.ID == r.pricing.ID {
			t.Fatal("pricing version", err)
		}
		for _, state := range []struct {
			resource Resource
			id       string
		}{{Providers, r.provider.ID}, {Models, r.model.ID}, {Versions, r.version.ID}, {Endpoints, r.endpoint.ID}, {Credentials, r.credential.ID}, {Prices, r.pricing.ID}} {
			if _, err = r.store.SetActive(ctx, a, state.resource, state.id, 1, false); err != nil {
				t.Fatal("deactivate", state.resource, err)
			}
		}
		models, _, err = r.store.ListVisible(ctx, a, "")
		if err != nil || len(models) != 0 {
			t.Fatal("inactive model advertised", err)
		}
		if _, err = r.store.ResolveTarget(ctx, a, r.endpoint.ID, false); err == nil {
			t.Fatal("inactive endpoint usable")
		}
		target, err := r.store.ResolveTarget(ctx, a, r.endpoint.ID, true)
		if err != nil || target.Version.ID != r.version.ID || target.Target.Identity.Version != r.version.ID {
			t.Fatal("historical target lost", err)
		}
		historical, err := r.store.HistoricalPricing(ctx, a, r.pricing.ID)
		if err != nil || historical.InputMicros != 9_007_199_254_740_993 || historical.Active {
			t.Fatal("historical pricing lost", err)
		}
	})
	t.Run("provider_kinds_and_capability_validation", func(t *testing.T) {
		a, _ := f.principal(t)
		s := catalogStore(t, f, nil, nil, nil)
		for _, kind := range []Kind{OpenAI, Anthropic, Gemini, VLLM, SGLang, Ollama, Compatible} {
			if _, err := s.CreateProvider(ctx, a, string(kind), kind); err != nil {
				t.Fatal(kind, err)
			}
		}
		if _, err := s.CreateProvider(ctx, a, "bad", Kind("unknown")); err == nil {
			t.Fatal("unknown kind")
		}
		p, err := s.CreateProvider(ctx, a, "anthropic", Anthropic)
		if err != nil {
			t.Fatal(err)
		}
		bad := caps()
		bad.Embeddings = true
		if _, err = s.CreateModel(ctx, a, Model{ProviderID: p.ID, Name: "unsupported", Capabilities: bad}); err == nil {
			t.Fatal("unsupported adapter capabilities")
		}
		r := registerFixture(t, f, a, "http://127.0.0.1:8000/v1", "")
		expanded := caps()
		expanded.ContextTokens++
		if _, err = s.CreateVersion(ctx, a, ModelVersion{ModelID: r.model.ID, Version: "bad", UpstreamModel: "safe", Capabilities: expanded, UsageReporting: UsageOptional}); err == nil {
			t.Fatal("version expansion")
		}
		if _, err = s.CreateEndpoint(ctx, a, Endpoint{VersionID: r.version.ID, BaseURL: "http://127.0.0.1:8000/v1", PolicyID: "fixture", Region: "local", CapacityDomain: "d", Capabilities: expanded, UsageReporting: UsageOptional}); err == nil {
			t.Fatal("endpoint expansion")
		}
		price := r.pricing
		price.InputMicros = -1
		if _, err = s.CreatePricing(ctx, a, price); err == nil {
			t.Fatal("negative price")
		}
	})
	t.Run("tenant_and_project_authorization", func(t *testing.T) {
		a, _ := f.principal(t)
		b, _ := f.principal(t)
		pa, err := f.tenants.CreateProject(ctx, a, "Project A")
		if err != nil {
			t.Fatal(err)
		}
		pb, err := f.tenants.CreateProject(ctx, a, "Project B")
		if err != nil {
			t.Fatal(err)
		}
		r := registerFixture(t, f, a, "http://127.0.0.1:8000/v1", pa.ID)
		_, raw, err := f.keys.Issue(ctx, a, identity.IssueRequest{ProjectID: pb.ID, Scopes: []string{tenant.ScopeInference, tenant.ScopeCatalogRead, tenant.ScopeCatalogWrite}})
		if err != nil {
			t.Fatal(err)
		}
		limited, err := f.auth.Authenticate(ctx, raw.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		visible, _, err := r.store.ListVisible(ctx, limited, "")
		if err != nil || len(visible) != 0 {
			t.Fatal("project visibility leak", err)
		}
		if _, err = r.store.ResolveTarget(ctx, limited, r.endpoint.ID, false); err == nil {
			t.Fatal("project endpoint read")
		}
		if _, err = r.store.SetActive(ctx, limited, Models, r.model.ID, 1, false); err == nil {
			t.Fatal("project write")
		}
		if _, err = r.store.CreateProvider(ctx, limited, "escalate", VLLM); err == nil {
			t.Fatal("project configured tenant provider")
		}
		page, err := r.store.List(ctx, limited, Endpoints, "", "")
		if err != nil || len(page.Data) != 0 || page.NextAfter != "" {
			t.Fatal("endpoint list/cursor leak", err)
		}
		if _, err = r.store.ResolveTarget(ctx, b, r.endpoint.ID, true); err == nil {
			t.Fatal("cross tenant history")
		}
		if _, err = r.store.HistoricalPricing(ctx, b, r.pricing.ID); err == nil {
			t.Fatal("cross tenant pricing")
		}
		_, raw, err = f.keys.Issue(ctx, a, identity.IssueRequest{Scopes: []string{tenant.ScopeInference}})
		if err != nil {
			t.Fatal(err)
		}
		noAdmin, err := f.auth.Authenticate(ctx, raw.Reveal())
		if err != nil {
			t.Fatal(err)
		}
		if _, err = r.store.CreateProvider(ctx, noAdmin, "denied", VLLM); err == nil {
			t.Fatal("missing admin scope accepted")
		}
	})
	t.Run("postgres_constraints_immutability_and_rls", func(t *testing.T) {
		a, _ := f.principal(t)
		b, _ := f.principal(t)
		r := registerFixture(t, f, a, "http://127.0.0.1:8000/v1", "")
		for _, table := range []string{"providers", "credential_refs", "models", "model_versions", "endpoints", "pricing"} {
			var count int
			if err := f.app.QueryRow(ctx, "SELECT count(*) FROM catalog."+table).Scan(&count); err != nil || count != 0 {
				t.Fatal("RLS missing context", table, err)
			}
			tx, err := persistence.BeginTenant(ctx, f.app, b.TenantID())
			if err != nil {
				t.Fatal(err)
			}
			if err = tx.QueryRow(ctx, "SELECT count(*) FROM catalog."+table+" WHERE tenant_id=$1", a.TenantID()).Scan(&count); err != nil || count != 0 {
				t.Fatal("cross tenant read", table, err)
			}
			tag, err := tx.Exec(ctx, "UPDATE catalog."+table+" SET active=false WHERE tenant_id=$1", a.TenantID())
			if err != nil || tag.RowsAffected() != 0 {
				t.Fatal("cross tenant update", table, err)
			}
			persistence.Rollback(tx)
		}
		tx, err := persistence.BeginTenant(ctx, f.app, a.TenantID())
		if err != nil {
			t.Fatal(err)
		}
		id, _ := tenant.NewID()
		_, err = db.New(tx).CreateModel(ctx, db.CreateModelParams{TenantID: a.TenantID(), ID: id, ProviderID: r.provider.ID, Name: "invalid", Capabilities: []byte(`{"chat":true}`)})
		var pgError *pgconn.PgError
		if !errors.As(err, &pgError) || pgError.Code != "23514" {
			t.Fatal("database capability check", err)
		}
		persistence.Rollback(tx)
		tx, err = persistence.BeginTenant(ctx, f.app, a.TenantID())
		if err != nil {
			t.Fatal(err)
		}
		_, err = tx.Exec(ctx, "UPDATE catalog.pricing SET input_micros=1 WHERE tenant_id=$1 AND id=$2", a.TenantID(), r.pricing.ID)
		if !errors.As(err, &pgError) || pgError.Code != "42501" {
			t.Fatal("app rewrote immutable price", err)
		}
		persistence.Rollback(tx)
		_, err = f.admin.Exec(ctx, "UPDATE catalog.pricing SET input_micros=1 WHERE tenant_id=$1 AND id=$2", a.TenantID(), r.pricing.ID)
		if !errors.As(err, &pgError) || pgError.Code != "23514" {
			t.Fatal("owner rewrote historical price", err)
		}
		other, err := r.store.CreateProvider(ctx, a, "Other", VLLM)
		if err != nil {
			t.Fatal(err)
		}
		cref, err := r.store.CreateCredential(ctx, a, other.ID, "secret://"+a.TenantID()+"/"+other.ID+"/version1")
		if err != nil {
			t.Fatal(err)
		}
		tx, err = persistence.BeginTenant(ctx, f.app, a.TenantID())
		if err != nil {
			t.Fatal(err)
		}
		id, _ = tenant.NewID()
		_, err = db.New(tx).CreateEndpoint(ctx, db.CreateEndpointParams{TenantID: a.TenantID(), ID: id, ProviderID: r.provider.ID, ModelID: r.model.ID, VersionID: r.version.ID, CredentialID: &cref.ID, BaseUrl: r.endpoint.BaseURL, PolicyID: "fixture", Region: "local", CapacityDomain: "d", Capabilities: marshalCaps(caps()), UsageReporting: string(UsageOptional)})
		if !errors.As(err, &pgError) || pgError.Code != "23503" {
			t.Fatal("composite provider/credential FK", err)
		}
		persistence.Rollback(tx)
		for _, query := range []string{"ALTER TABLE catalog.models DISABLE ROW LEVEL SECURITY", "SET ROLE hgw_catalog_owner", "DELETE FROM catalog.pricing"} {
			if _, err = f.app.Exec(ctx, query); err == nil {
				t.Fatal("catalog role escalation", query)
			}
		}
	})
	t.Run("concurrent_registry_updates_and_audit_rollback", func(t *testing.T) {
		a, _ := f.principal(t)
		r := registerFixture(t, f, a, "http://127.0.0.1:8000/v1", "")
		var wins atomic.Int64
		var failures atomic.Int64
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := r.store.SetActive(ctx, a, Models, r.model.ID, 1, false)
				if err == nil {
					wins.Add(1)
				} else if !errors.Is(err, ErrConflict) {
					failures.Add(1)
				}
			}()
		}
		wg.Wait()
		if wins.Load() != 1 || failures.Load() != 0 {
			t.Fatal("optimistic update race", wins.Load(), failures.Load())
		}
		f.auditFail.Store(true)
		_, err := r.store.CreateProvider(ctx, a, "rolled back", VLLM)
		f.auditFail.Store(false)
		if err == nil {
			t.Fatal("audit failure committed")
		}
		var count int
		if err = f.admin.QueryRow(ctx, "SELECT count(*) FROM catalog.providers WHERE tenant_id=$1 AND name='rolled back'", a.TenantID()).Scan(&count); err != nil || count != 0 {
			t.Fatal("audit rollback", err)
		}
	})
}

type testSecretResolver struct {
	expected SecretRequest
	calls    atomic.Int64
	mismatch bool
}

func (r *testSecretResolver) Resolve(ctx context.Context, request SecretRequest) (ResolvedCredential, error) {
	r.calls.Add(1)
	if request != r.expected {
		return ResolvedCredential{}, tenant.ErrForbidden
	}
	credential, _ := NewCredential("bound-provider-secret")
	binding := request
	if r.mismatch {
		binding.ProviderID = "wrong-provider"
	}
	return ResolvedCredential{Binding: binding, Secret: credential}, nil
}
func TestCatalogFactoryActualTransport(t *testing.T) {
	f := newCatalogFixture(t)
	ctx := context.Background()
	a, _ := f.principal(t)
	var calls atomic.Int64
	server := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer bound-provider-secret" {
			t.Error("provider credential isolation")
		}
		var body struct {
			Model string `json:"model"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "upstream-name" {
			t.Error("upstream identity mapping")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"factory","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	})
	r := registerFixture(t, f, a, server.URL+"/v1", "")
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	rule := Rule{ID: "fixture", TenantID: a.TenantID(), Kind: VLLM, BaseURL: server.URL + "/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, AllowLoopback: true}
	r.store = catalogStore(t, f, []Rule{rule}, nil, roots)
	resolver := &testSecretResolver{expected: SecretRequest{a.TenantID(), r.provider.ID, r.credential.ID, r.credential.Reference}}
	factory, err := NewFactory(r.store, resolver)
	if err != nil {
		t.Fatal(err)
	}
	client, err := factory.Client(ctx, a, r.endpoint.ID)
	if err != nil {
		t.Fatal("registered factory", err)
	}
	defer client.Close()
	req := request()
	req.Model = r.model.ID
	response, err := client.Complete(ctx, req, 1)
	if err != nil || response.Target.ModelID != r.model.ID || response.Target.Version != r.version.ID {
		t.Fatal("actual transport", err)
	}
	if calls.Load() != 1 || resolver.calls.Load() != 1 {
		t.Fatal("wrong transport/resolver attempts")
	}
	resolver.mismatch = true
	if _, err = factory.Client(ctx, a, r.endpoint.ID); err == nil {
		t.Fatal("mismatched secret binding accepted")
	}
	noSecrets, _ := NewFactory(r.store, nil)
	if _, err = noSecrets.Client(ctx, a, r.endpoint.ID); err == nil {
		t.Fatal("missing secret backend accepted")
	}
	if _, err = r.store.SetActive(ctx, a, Credentials, r.credential.ID, 1, false); err != nil {
		t.Fatal(err)
	}
	if _, err = client.Complete(ctx, req, 1); err == nil || calls.Load() != 1 {
		t.Fatal("deactivated credential dispatched")
	}
}
