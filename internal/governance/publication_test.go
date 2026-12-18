// FILE SPECIFICATION — L2 STANDARD
// Path: internal/governance/publication_test.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Verify atomic immutable policy publication and snapshot revalidation.
//
// Boundaries / invariants:
// No replacing concurrent database evidence with mocks.
//
// Dependency boundary:
// Scoped identity, catalog, immutable snapshots, persistence and audit contracts; no provider call.
//
// Verification expectations:
// Test concurrent publish, stale version and audit rollback.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

//go:build integration

package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"hybrid-ai-gateway/internal/audit"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"
)

func requireOK(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func denied(t *testing.T, err error) {
	t.Helper()
	if err == nil {
		t.Fatal("authorization unexpectedly succeeded")
	}
}
func caps() inference.Capabilities {
	return inference.Capabilities{Chat: true, Streaming: true, Sampling: true, ContextTokens: 8192, MaxOutputTokens: 1024}
}

type fixtureDNS struct{}

func (fixtureDNS) LookupNetIP(context.Context, string, string) ([]netip.Addr, error) {
	return []netip.Addr{netip.MustParseAddr("93.184.216.34")}, nil
}
func setup(t *testing.T, f *catalogFixture, a tenant.AuthContext, project string) (*Store, PolicySpec) {
	t.Helper()
	ctx := context.Background()
	rules := []catalog.Rule{{ID: "local", TenantID: a.TenantID(), Kind: catalog.VLLM, BaseURL: "http://127.0.0.1:8000/v1", Local: true, AllowLoopback: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}, {ID: "cloud", TenantID: a.TenantID(), Kind: catalog.Compatible, BaseURL: "https://approved.example/v1"}}
	security, err := catalog.NewSecurity(rules, fixtureDNS{}, catalog.EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil)
	requireOK(t, err)
	registry, err := catalog.NewStore(f.tenants, security)
	requireOK(t, err)
	provider, err := registry.CreateProvider(ctx, a, "Local", catalog.VLLM)
	requireOK(t, err)
	model, err := registry.CreateModel(ctx, a, catalog.Model{ProviderID: provider.ID, ProjectID: project, Name: "Model", Capabilities: caps(), Visible: true})
	requireOK(t, err)
	version, err := registry.CreateVersion(ctx, a, catalog.ModelVersion{ModelID: model.ID, Version: "v1", UpstreamModel: "private-model", Capabilities: caps(), UsageReporting: catalog.UsageOptional})
	requireOK(t, err)
	endpoint, err := registry.CreateEndpoint(ctx, a, catalog.Endpoint{VersionID: version.ID, BaseURL: rules[0].BaseURL, PolicyID: "local", Region: "vn", CapacityDomain: "local", Capabilities: caps(), UsageReporting: catalog.UsageOptional})
	requireOK(t, err)
	price, err := registry.CreatePricing(ctx, a, catalog.Pricing{VersionID: version.ID, Version: 1, Currency: "USD", UnitTokens: 1000000, InputMicros: 10, OutputMicros: 20, EffectiveFrom: time.Now().Add(-time.Minute)})
	requireOK(t, err)
	cache, err := configuration.NewMemory(128)
	requireOK(t, err)
	store, err := NewStore(f.tenants, registry, cache, nil)
	requireOK(t, err)
	return store, PolicySpec{Aliases: []string{"assistant"}, AllowedProviders: []string{provider.ID}, AllowedModels: []string{model.ID}, AllowedEndpoints: []string{endpoint.ID}, Candidates: []Candidate{{ProviderID: provider.ID, ModelID: model.ID, ModelVersionID: version.ID, EndpointID: endpoint.ID, PricingID: price.ID}}, LocalOnly: true, Regions: []string{"vn"}, RequiredCapabilities: caps(), Strategies: []string{"direct"}}
}
func publish(t *testing.T, s *Store, a tenant.AuthContext, spec PolicySpec, project string) (Policy, Version) {
	t.Helper()
	ctx := context.Background()
	p, err := s.Create(ctx, a, project, "Policy")
	requireOK(t, err)
	v, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
	requireOK(t, err)
	p, err = s.Publish(ctx, a, p.ID, v.ID, p.Revision)
	requireOK(t, err)
	return p, v
}
func TestPublicationAndRevocation(t *testing.T) {
	f := newCatalogFixture(t)
	a, secret := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	aliases, _, err := s.Aliases(ctx, a, "")
	requireOK(t, err)
	if len(aliases) != 0 {
		t.Fatal("unpublished model advertised")
	}
	p, v := publish(t, s, a, spec, "")
	snap, err := s.ResolveAlias(ctx, a, "assistant")
	requireOK(t, err)
	aliases, _, err = s.Aliases(ctx, a, "")
	requireOK(t, err)
	if len(aliases) != 1 || aliases[0].ID != "assistant" {
		t.Fatal("alias visibility")
	}
	attempt := Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct", LocalOnly: true, RequiredCapabilities: caps()}
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	requireOK(t, err)
	attempt.Fallback = true
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	denied(t, err)
	attempt.Fallback = false
	attempt.EndpointID, _ = tenant.NewID()
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	denied(t, err)
	attempt.EndpointID = spec.Candidates[0].EndpointID
	attempt.Regions = []string{"us"}
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	denied(t, err)
	attempt.Regions = nil
	attempt.Strategy = "unsupported"
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	denied(t, err)
	attempt.Strategy = "direct"
	_, err = s.Publish(ctx, a, p.ID, v.ID, 1)
	if !errors.Is(err, ErrConflict) {
		t.Fatal("stale publication", err)
	}
	_, err = s.Revoke(ctx, a, p.ID, p.Revision)
	requireOK(t, err)
	_, err = s.AuthorizeAttempt(ctx, a, snap, attempt)
	denied(t, err)
	_, err = s.ResolveAlias(ctx, a, "assistant")
	denied(t, err)
	history, err := s.GetVersion(ctx, a, p.ID, v.ID)
	requireOK(t, err)
	if history.ID != v.ID {
		t.Fatal("history lost")
	}
	rows, err := audit.List(ctx, f.tenants, a, "")
	requireOK(t, err)
	raw, _ := json.Marshal(rows)
	if strings.Contains(string(raw), secret.Reveal()) || strings.Contains(string(raw), "private-model") || strings.Contains(string(raw), "127.0.0.1") || strings.Contains(string(raw), "secret://") {
		t.Fatal("audit leaked data")
	}
	found := false
	for _, r := range rows {
		if r.Action == "policy.publish" {
			found = true
			if r.NewVersion != v.ID || r.ResourceID != p.ID || r.ActorKeyID != a.KeyID() || !tenant.ValidID(r.CorrelationID) || r.Outcome != "committed" || r.OccurredAt.IsZero() {
				t.Fatal("incomplete audit")
			}
		}
	}
	if !found {
		t.Fatal("missing publication audit")
	}
	for _, table := range []string{"routing.policy_versions", "routing.policy_targets", "audit.events"} {
		_, err = f.admin.Exec(ctx, "UPDATE "+table+" SET tenant_id=tenant_id WHERE tenant_id=$1", a.TenantID())
		denied(t, err)
	}
}
func TestConcurrentPublicationAndAuditRollback(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	p, err := s.Create(ctx, a, "", "Concurrent")
	requireOK(t, err)
	v, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
	requireOK(t, err)
	f.auditFail.Store(true)
	_, err = s.Publish(ctx, a, p.ID, v.ID, p.Revision)
	if !errors.Is(err, tenant.ErrUnavailable) {
		t.Fatal("audit did not abort", err)
	}
	f.auditFail.Store(false)
	got, err := s.Get(ctx, a, p.ID)
	requireOK(t, err)
	if got.ActiveVersionID != "" || got.Revision != p.Revision {
		t.Fatal("partial publish")
	}
	rows, _, err := s.Aliases(ctx, a, "")
	requireOK(t, err)
	if len(rows) > 0 {
		t.Fatal("partial aliases")
	}
	var count int
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM audit.events WHERE resource_id=$1 AND action='policy.publish'", p.ID).Scan(&count))
	if count != 0 {
		t.Fatal("rolled-back audit visible")
	}
	const n = 8
	var wg sync.WaitGroup
	results := make(chan error, n)
	for range n {
		wg.Go(func() { _, err := s.Publish(ctx, a, p.ID, v.ID, p.Revision); results <- err })
	}
	wg.Wait()
	close(results)
	wins := 0
	for err := range results {
		if err == nil {
			wins++
		} else if !errors.Is(err, ErrConflict) {
			t.Fatal("unexpected concurrency failure", err)
		}
	}
	if wins != 1 {
		t.Fatal("publication not serialized", wins)
	}
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM audit.events WHERE resource_id=$1 AND action='policy.publish'", p.ID).Scan(&count))
	if count != 1 {
		t.Fatal("non-atomic duplicate audit")
	}
	// Same alias cannot be taken by a second policy; its pointer and audit roll back.
	other, err := s.Create(ctx, a, "", "Other")
	requireOK(t, err)
	v2, other, err := s.CreateVersion(ctx, a, other.ID, other.Revision, spec)
	requireOK(t, err)
	_, err = s.Publish(ctx, a, other.ID, v2.ID, other.Revision)
	if !errors.Is(err, ErrConflict) {
		t.Fatal("alias conflict", err)
	}
	other, err = s.Get(ctx, a, other.ID)
	requireOK(t, err)
	if other.ActiveVersionID != "" {
		t.Fatal("alias conflict committed pointer")
	}
}
func TestTenantProjectAndDatabaseGuards(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	b, _ := f.principal(t)
	ctx := context.Background()
	project, err := f.tenants.CreateProject(ctx, a, "Project")
	requireOK(t, err)
	s, spec := setup(t, f, a, project.ID)
	p, v := publish(t, s, a, spec, project.ID)
	_, err = s.Get(ctx, b, p.ID)
	denied(t, err)
	_, err = s.Publish(ctx, b, p.ID, v.ID, p.Revision)
	denied(t, err)
	_, err = s.Snapshot(ctx, tenant.AuthContext{}, p.ID)
	denied(t, err)
	_, secret, err := f.keys.Issue(ctx, a, identity.IssueRequest{ProjectID: project.ID, Scopes: []string{tenant.ScopeInference, tenant.ScopePolicyRead, tenant.ScopeAuditRead}})
	requireOK(t, err)
	limited, err := f.auth.Authenticate(ctx, secret.Reveal())
	requireOK(t, err)
	snap, err := s.Snapshot(ctx, limited, p.ID)
	requireOK(t, err)
	_, err = s.Create(ctx, limited, project.ID, "Forbidden")
	denied(t, err)
	other, err := f.tenants.CreateProject(ctx, a, "Other")
	requireOK(t, err)
	_, second, err := f.keys.Issue(ctx, a, identity.IssueRequest{ProjectID: other.ID, Scopes: []string{tenant.ScopeInference, tenant.ScopePolicyRead}})
	requireOK(t, err)
	sibling, err := f.auth.Authenticate(ctx, second.Reveal())
	requireOK(t, err)
	_, err = s.Get(ctx, sibling, p.ID)
	denied(t, err)
	_, err = s.AuthorizeAttempt(ctx, sibling, snap, Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"})
	denied(t, err)
	aliases, _, err := s.Aliases(ctx, sibling, "")
	requireOK(t, err)
	if len(aliases) != 0 {
		t.Fatal("cross-project alias")
	}
	// A tenant-wide policy must not expose a project-owned model.
	broad, err := s.Create(ctx, a, "", "Broad")
	requireOK(t, err)
	_, _, err = s.CreateVersion(ctx, a, broad.ID, broad.Revision, spec)
	denied(t, err)
	for _, q := range []string{"UPDATE audit.events SET action='changed'", "DELETE FROM audit.events", "ALTER TABLE routing.policies DISABLE ROW LEVEL SECURITY", "ALTER ROLE hgw_app BYPASSRLS", "SET ROLE hgw_governance_owner"} {
		_, err = f.app.Exec(ctx, q)
		denied(t, err)
	}
	for _, scope := range []string{"", "invalid", b.TenantID()} {
		tx, err := f.app.Begin(ctx)
		requireOK(t, err)
		_, err = tx.Exec(ctx, "SELECT set_config('app.tenant_id',$1,true)", scope)
		requireOK(t, err)
		var count int
		err = tx.QueryRow(ctx, "SELECT count(*) FROM routing.policies").Scan(&count)
		if scope == "invalid" {
			denied(t, err)
		} else {
			requireOK(t, err)
			if count != 0 {
				t.Fatal("RLS context leak")
			}
		}
		persistence.Rollback(tx)
	}
	tx, err := persistence.BeginTenant(ctx, f.app, a.TenantID())
	requireOK(t, err)
	_, err = tx.Exec(ctx, "INSERT INTO routing.aliases(tenant_id,name,policy_id,version_id) VALUES($1,'wrong',$2,$3)", a.TenantID(), broad.ID, v.ID)
	denied(t, err)
	persistence.Rollback(tx)
	// Deferred mandatory-audit check protects even direct SQL pointer changes.
	tx, err = persistence.BeginTenant(ctx, f.app, a.TenantID())
	requireOK(t, err)
	_, err = tx.Exec(ctx, "UPDATE routing.policies SET active_version_id=NULL,published_at=NULL,revision=revision+1 WHERE tenant_id=$1 AND id=$2", a.TenantID(), p.ID)
	requireOK(t, err)
	denied(t, tx.Commit(ctx))
	requireOK(t, CheckDatabase(ctx, f.app))
	requireOK(t, persistence.ValidateAppRole(ctx, f.app))
	// Concurrent readers use a two-connection pool; SET LOCAL never crosses tenants.
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			err := f.tenants.Read(ctx, b, tenant.ScopePolicyRead, func(ctx context.Context, tx pgx.Tx) error {
				var count int
				if err := tx.QueryRow(ctx, "SELECT count(*) FROM routing.policies WHERE tenant_id=$1", a.TenantID()).Scan(&count); err != nil {
					return err
				}
				if count != 0 {
					return fmt.Errorf("tenant leak")
				}
				return nil
			})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
}

type brokenCache struct{}

func (brokenCache) Put(*configuration.PolicySnapshot) error { return errors.New("cache unavailable") }
func (brokenCache) Get(string, string, string, time.Time) (*configuration.PolicySnapshot, error) {
	return nil, configuration.ErrSnapshot
}
func TestFreshnessPrincipalAndFailures(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	ctx := context.Background()
	s, spec := setup(t, f, a, "")
	p, _ := publish(t, s, a, spec, "")
	snap, err := s.Snapshot(ctx, a, p.ID)
	requireOK(t, err)
	in := Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"}
	_, err = s.AuthorizeAttempt(ctx, a, nil, in)
	denied(t, err)
	id := snap.Identity()
	id.LoadedAt = time.Now().Add(-time.Minute)
	id.PublishedAt = id.LoadedAt.Add(-time.Minute)
	id.ValidUntil = id.LoadedAt.Add(time.Second)
	stale, err := configuration.NewSnapshot(id, snap.Spec(), snap.Targets())
	requireOK(t, err)
	_, err = s.AuthorizeAttempt(ctx, a, stale, in)
	denied(t, err)
	s.cache = brokenCache{}
	_, err = s.Snapshot(ctx, a, p.ID)
	denied(t, err)
	_, err = s.CachedSnapshot(ctx, a, p.ID)
	denied(t, err)
	// Cache is advisory: authoritative revalidation can proceed without its reads.
	_, err = s.AuthorizeAttempt(ctx, a, snap, in)
	requireOK(t, err)
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	_, err = s.AuthorizeAttempt(cancelled, a, snap, in)
	denied(t, err)
	_, err = s.catalog.SetActive(ctx, a, catalog.Endpoints, in.EndpointID, 1, false)
	requireOK(t, err)
	_, err = s.AuthorizeAttempt(ctx, a, snap, in)
	denied(t, err)
	aliases, _, err := s.Aliases(ctx, a, "")
	requireOK(t, err)
	if len(aliases) != 0 {
		t.Fatal("inactive endpoint advertised")
	}
	_, err = s.catalog.SetActive(ctx, a, catalog.Endpoints, in.EndpointID, 2, true)
	requireOK(t, err)
	// A principal revoked after planning is rejected even with a fresh cached snapshot.
	_, child, err := f.keys.Issue(ctx, a, identity.IssueRequest{Scopes: []string{tenant.ScopeInference}})
	requireOK(t, err)
	actor, err := f.auth.Authenticate(ctx, child.Reveal())
	requireOK(t, err)
	s.cache, _ = configuration.NewMemory(16)
	childSnap, err := s.Snapshot(ctx, actor, p.ID)
	requireOK(t, err)
	requireOK(t, f.keys.Revoke(ctx, a, actor.KeyID()))
	_, err = s.CachedSnapshot(ctx, actor, p.ID)
	denied(t, err)
	_, err = s.AuthorizeAttempt(ctx, actor, childSnap, in)
	denied(t, err)
	// Database unavailability never uses the cached decision as authorization.
	f.app.Close()
	_, err = s.AuthorizeAttempt(ctx, a, snap, in)
	denied(t, err)
}
func TestPrivacyFallbackAndSpendingContracts(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	reg := s.catalog
	provider, err := reg.CreateProvider(ctx, a, "Cloud", catalog.Compatible)
	requireOK(t, err)
	m, err := reg.CreateModel(ctx, a, catalog.Model{ProviderID: provider.ID, Name: "Cloud", Capabilities: caps(), Visible: true})
	requireOK(t, err)
	v, err := reg.CreateVersion(ctx, a, catalog.ModelVersion{ModelID: m.ID, Version: "v1", UpstreamModel: "cloud", Capabilities: caps(), UsageReporting: catalog.UsageOptional})
	requireOK(t, err)
	e, err := reg.CreateEndpoint(ctx, a, catalog.Endpoint{VersionID: v.ID, BaseURL: "https://approved.example/v1", PolicyID: "cloud", Region: "us", CapacityDomain: "cloud", Capabilities: caps(), UsageReporting: catalog.UsageOptional})
	requireOK(t, err)
	price, err := reg.CreatePricing(ctx, a, catalog.Pricing{VersionID: v.ID, Version: 1, Currency: "USD", UnitTokens: 1000000, InputMicros: 10, OutputMicros: 20, EffectiveFrom: time.Now().Add(-time.Minute)})
	requireOK(t, err)
	spec.Candidates = append(spec.Candidates, Candidate{ProviderID: provider.ID, ModelID: m.ID, ModelVersionID: v.ID, EndpointID: e.ID, PricingID: price.ID})
	spec.AllowedProviders = append(spec.AllowedProviders, provider.ID)
	spec.AllowedModels = append(spec.AllowedModels, m.ID)
	spec.AllowedEndpoints = append(spec.AllowedEndpoints, e.ID)
	spec.FallbackEndpoints = []string{e.ID}
	spec.Regions = append(spec.Regions, "us")
	p, err := s.Create(ctx, a, "", "Privacy")
	requireOK(t, err)
	_, _, err = s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
	denied(t, err)
	spec.LocalOnly = false
	spec.AllowCloud = true
	spec.Spending = &configuration.Spending{Currency: "USD", MaxRequestMicros: 100, MaxPeriodMicros: 1000, PeriodSeconds: 3600}
	version, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
	requireOK(t, err)
	p, err = s.Publish(ctx, a, p.ID, version.ID, p.Revision)
	requireOK(t, err)
	snap, err := s.Snapshot(ctx, a, p.ID)
	requireOK(t, err)
	_, err = s.AuthorizeAttempt(ctx, a, snap, Attempt{EndpointID: e.ID, Strategy: "direct", Fallback: true, LocalOnly: true})
	if !errors.Is(err, tenant.ErrForbidden) {
		t.Fatal("local-only cloud fallback", err)
	}
	_, err = s.AuthorizeAttempt(ctx, a, snap, Attempt{EndpointID: e.ID, Strategy: "direct", Fallback: true})
	if !errors.Is(err, tenant.ErrUnavailable) {
		t.Fatal("missing budget feasibility accepted", err)
	}
	// Region and capability constraints are hard publication filters.
	invalid := spec.Clone()
	invalid.Aliases = []string{"invalid"}
	invalid.Regions = []string{"vn"}
	_, _, err = s.CreateVersion(ctx, a, p.ID, p.Revision, invalid)
	denied(t, err)
	invalid = spec.Clone()
	invalid.RequiredCapabilities.Tools = true
	_, _, err = s.CreateVersion(ctx, a, p.ID, p.Revision, invalid)
	denied(t, err)
}

func TestPersistentAuditFailureRollsBackPolicyAndCatalog(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	p, err := s.Create(ctx, a, "", "Audit fault")
	requireOK(t, err)
	v, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
	requireOK(t, err)
	_, err = f.admin.Exec(ctx, `CREATE FUNCTION audit.inject_failure() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN IF NEW.action IN('policy.publish','catalog.provider.create') THEN RAISE EXCEPTION 'injected audit storage failure';END IF;RETURN NEW;END $$; CREATE TRIGGER injected BEFORE INSERT ON audit.events FOR EACH ROW EXECUTE FUNCTION audit.inject_failure()`)
	requireOK(t, err)
	_, err = s.Publish(ctx, a, p.ID, v.ID, p.Revision)
	if !errors.Is(err, tenant.ErrUnavailable) {
		t.Fatal("audit SQL failure not surfaced", err)
	}
	got, err := s.Get(ctx, a, p.ID)
	requireOK(t, err)
	if got.Revision != p.Revision || got.ActiveVersionID != "" {
		t.Fatal("policy persisted without audit")
	}
	_, err = s.catalog.CreateProvider(ctx, a, "Must rollback", catalog.VLLM)
	if !errors.Is(err, tenant.ErrUnavailable) {
		t.Fatal("catalog audit failure not surfaced", err)
	}
	var count int
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM catalog.providers WHERE tenant_id=$1 AND name='Must rollback'", a.TenantID()).Scan(&count))
	if count != 0 {
		t.Fatal("catalog persisted without audit")
	}
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM routing.aliases WHERE tenant_id=$1", a.TenantID()).Scan(&count))
	if count != 0 {
		t.Fatal("aliases persisted without audit")
	}
}

func TestConsistentSnapshotsDuringPublication(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	p, old := publish(t, s, a, spec, "")
	nextSpec := spec.Clone()
	nextSpec.Aliases = []string{"new-alias"}
	newVersion, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, nextSpec)
	requireOK(t, err)
	expected := map[string]string{old.ID: "assistant", newVersion.ID: "new-alias"}
	policyID := p.ID
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 20 {
				snap, err := s.Snapshot(ctx, a, policyID)
				if errors.Is(err, configuration.ErrSnapshot) {
					continue
				}
				if err != nil {
					t.Error(err)
					return
				}
				if expected[snap.Identity().VersionID] != snap.Spec().Aliases[0] || snap.Targets()[0].Target.Identity.EndpointID != snap.Spec().Candidates[0].EndpointID {
					t.Error("mixed policy/catalog snapshot")
				}
			}
		})
	}
	for i := 0; i < 12; i++ {
		id := newVersion.ID
		if i%2 == 1 {
			id = old.ID
		}
		p, err = s.Publish(ctx, a, p.ID, id, p.Revision)
		requireOK(t, err)
	}
	wg.Wait()
	// Publishing a new version invalidates old plans even when endpoints are identical.
	stale, err := s.Snapshot(ctx, a, policyID)
	requireOK(t, err)
	id := newVersion.ID
	if p.ActiveVersionID == id {
		id = old.ID
	}
	p, err = s.Publish(ctx, a, p.ID, id, p.Revision)
	requireOK(t, err)
	_, err = s.AuthorizeAttempt(ctx, a, stale, Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"})
	if !errors.Is(err, configuration.ErrSnapshot) {
		t.Fatal("superseded plan accepted", err)
	}
}

type blockingBudget struct{ entered, release chan struct{} }

func (b *blockingBudget) Feasible(ctx context.Context, q BudgetCheck) (BudgetDecision, error) {
	close(b.entered)
	select {
	case <-b.release:
		return BudgetDecision{TenantID: q.TenantID, ProjectID: q.ProjectID, KeyID: q.KeyID, PolicyVersion: q.PolicyVersion, EndpointID: q.EndpointID, Allowed: true, ValidUntil: time.Now().Add(time.Second)}, nil
	case <-ctx.Done():
		return BudgetDecision{}, ctx.Err()
	}
}
func TestRevocationOrderingAtAuthorizationDecision(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	spec.Spending = &configuration.Spending{Currency: "USD", MaxRequestMicros: 1, MaxPeriodMicros: 10, PeriodSeconds: 3600}
	p, _ := publish(t, s, a, spec, "")
	snap, err := s.Snapshot(ctx, a, p.ID)
	requireOK(t, err)
	b := &blockingBudget{make(chan struct{}), make(chan struct{})}
	s.budget = b
	decision := make(chan error, 1)
	go func() {
		_, err := s.AuthorizeAttempt(ctx, a, snap, Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"})
		decision <- err
	}()
	select {
	case <-b.entered:
	case <-time.After(time.Second):
		t.Fatal("authorization did not enter shared lock")
	}
	revoked := make(chan error, 1)
	go func() { _, err := s.Revoke(ctx, a, p.ID, p.Revision); revoked <- err }()
	select {
	case err := <-revoked:
		t.Fatal("revocation crossed active shared decision", err)
	case <-time.After(30 * time.Millisecond):
	}
	close(b.release)
	requireOK(t, <-decision)
	requireOK(t, <-revoked)
	_, err = s.AuthorizeAttempt(ctx, a, snap, Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"})
	denied(t, err)
}

type suppliedCache struct{ snapshot *configuration.PolicySnapshot }

func (suppliedCache) Put(*configuration.PolicySnapshot) error { return nil }
func (c suppliedCache) Get(string, string, string, time.Time) (*configuration.PolicySnapshot, error) {
	return c.snapshot, nil
}

func TestCachedSnapshotVerifiesReturnedPayload(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	p, _ := publish(t, s, a, spec, "")
	ctx := context.Background()
	base, err := s.Snapshot(ctx, a, p.ID)
	requireOK(t, err)
	cases := []string{"stale", "tenant", "key", "project", "policy", "spec", "targets", "nil"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			id := base.Identity()
			content := base.Spec()
			targets := base.Targets()
			switch name {
			case "stale":
				id.LoadedAt = time.Now().Add(-time.Minute)
				id.PublishedAt = id.LoadedAt.Add(-time.Minute)
				id.ValidUntil = id.LoadedAt.Add(time.Second)
			case "tenant":
				id.TenantID, _ = tenant.NewID()
			case "key":
				id.ActorKeyID, _ = tenant.NewID()
			case "project":
				id.ProjectID, _ = tenant.NewID()
			case "policy":
				id.PolicyID, _ = tenant.NewID()
			case "spec":
				content.Aliases = []string{"tampered"}
			case "targets":
				targets[0].Target.CredentialRef = "secret://wrong-binding"
			}
			var bad *configuration.PolicySnapshot
			if name != "nil" {
				bad, err = configuration.NewSnapshot(id, content, targets)
				requireOK(t, err)
			}
			s.cache = suppliedCache{bad}
			_, err = s.CachedSnapshot(ctx, a, p.ID)
			if !errors.Is(err, configuration.ErrSnapshot) {
				t.Fatal("invalid cache payload accepted", err)
			}
		})
	}
	s.cache = suppliedCache{base}
	_, err = s.CachedSnapshot(ctx, a, p.ID)
	requireOK(t, err)
}

func TestPolicyNameLengthMatchesSchema(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, _ := setup(t, f, a, "")
	_, err := s.Create(context.Background(), a, "", strings.Repeat("p", 101))
	if !errors.Is(err, tenant.ErrInvalid) {
		t.Fatal("overlong policy name did not return invalid input", err)
	}
	// Rejection should happen before persistence, even if the database is down.
	f.app.Close()
	_, err = s.Create(context.Background(), a, "", strings.Repeat("p", 101))
	if !errors.Is(err, tenant.ErrInvalid) {
		t.Fatal("name validation deferred to database", err)
	}
}

type feasibilityFunc func(context.Context, BudgetCheck) (BudgetDecision, error)

func (f feasibilityFunc) Feasible(ctx context.Context, q BudgetCheck) (BudgetDecision, error) {
	return f(ctx, q)
}
func TestFeasibilityIsBoundToProjectAndPrincipal(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	spec.Spending = &configuration.Spending{Currency: "USD", MaxRequestMicros: 1, MaxPeriodMicros: 10, PeriodSeconds: 3600}
	p, _ := publish(t, s, a, spec, "")
	project, err := f.tenants.CreateProject(ctx, a, "Scoped")
	requireOK(t, err)
	_, secret, err := f.keys.Issue(ctx, a, identity.IssueRequest{ProjectID: project.ID, Scopes: []string{tenant.ScopeInference}})
	requireOK(t, err)
	actor, err := f.auth.Authenticate(ctx, secret.Reveal())
	requireOK(t, err)
	snap, err := s.Snapshot(ctx, actor, p.ID)
	requireOK(t, err)
	in := Attempt{EndpointID: spec.Candidates[0].EndpointID, Strategy: "direct"}
	for _, bad := range []string{"", "key", "project", "tenant", "version", "endpoint", "stale", "error"} {
		t.Run(bad, func(t *testing.T) {
			s.budget = feasibilityFunc(func(ctx context.Context, q BudgetCheck) (BudgetDecision, error) {
				if q.ProjectID != project.ID || q.KeyID != actor.KeyID() {
					t.Error("wrong feasibility scope")
				}
				d := BudgetDecision{TenantID: q.TenantID, ProjectID: q.ProjectID, KeyID: q.KeyID, PolicyVersion: q.PolicyVersion, EndpointID: q.EndpointID, Allowed: true, ValidUntil: time.Now().Add(time.Second)}
				switch bad {
				case "key":
					d.KeyID = a.KeyID()
				case "project":
					d.ProjectID = ""
				case "tenant":
					d.TenantID, _ = tenant.NewID()
				case "version":
					d.PolicyVersion, _ = tenant.NewID()
				case "endpoint":
					d.EndpointID, _ = tenant.NewID()
				case "stale":
					d.ValidUntil = time.Now().Add(-time.Second)
				case "error":
					return d, tenant.ErrUnavailable
				}
				return d, nil
			})
			_, err := s.AuthorizeAttempt(ctx, actor, snap, in)
			if bad == "" {
				requireOK(t, err)
			} else {
				denied(t, err)
			}
		})
	}
}

func TestServerDeclaredCommitAbortIsNotUnknown(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, _ := setup(t, f, a, "")
	ctx := context.Background()
	// The deferred mandatory-audit trigger rejects this deliberately defective
	// writer. PostgreSQL sends an integrity error and rolls back the transaction.
	defective, err := tenant.NewStore(f.app, tenant.AuditFunc(func(context.Context, pgx.Tx, tenant.AuditEvent) error { return nil }))
	requireOK(t, err)
	s.tenants = defective
	_, err = s.Create(ctx, a, "", "No audit")
	if !errors.Is(err, tenant.ErrUnavailable) || errors.Is(err, tenant.ErrUnknownOutcome) {
		t.Fatal("definitive server rollback misclassified", err)
	}
	var count int
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM routing.policies WHERE tenant_id=$1 AND name='No audit'", a.TenantID()).Scan(&count))
	if count != 0 {
		t.Fatal("server abort committed policy")
	}
}

func TestUnknownCommitSQLStateStillRequiresReadback(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, _ := setup(t, f, a, "")
	ctx := context.Background()
	// 40003 explicitly means statement_completion_unknown; it must never be
	// grouped with serialization/deadlock rollback SQLSTATEs merely by prefix.
	_, err := f.admin.Exec(ctx, `CREATE FUNCTION routing.inject_unknown_state() RETURNS trigger LANGUAGE plpgsql AS $$BEGIN RAISE EXCEPTION 'unknown completion' USING ERRCODE='40003';END $$;CREATE CONSTRAINT TRIGGER injected_unknown AFTER INSERT ON routing.policies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION routing.inject_unknown_state()`)
	requireOK(t, err)
	_, err = s.Create(ctx, a, "", "Uncertain")
	if !errors.Is(err, tenant.ErrUnknownOutcome) {
		t.Fatal("unknown completion treated as definite rollback", err)
	}
	var count int
	requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM routing.policies WHERE tenant_id=$1 AND name='Uncertain'", a.TenantID()).Scan(&count))
	if count != 0 {
		t.Fatal("failed transaction was replayed")
	}
}
