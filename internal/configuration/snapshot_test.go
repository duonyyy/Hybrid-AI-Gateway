// FILE SPECIFICATION — L2 STANDARD
// Path: internal/configuration/snapshot_test.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Verify snapshot.go: provide immutable published policy/catalog snapshot consumption and freshness semantics.
//
// Boundaries / invariants:
// Preserve the production contract: No mutable shared request state; fail closed on stale/unknown authorization. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Read-only versioned governance/catalog data; no execution or dispatch ownership.
//
// Verification expectations:
// Test concurrent snapshot reads, revocation and version changes.
//
// Task requirement context: GW-M2-T03-R01, GW-M2-T03-R02
// Task prerequisites: M2-T01, M2-T02
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T03-POLICY-PUBLICATION/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package configuration

import (
	"encoding/json"
	"fmt"
	"hybrid-ai-gateway/internal/inference"
	"strings"
	"sync"
	"testing"
	"time"
)

func sample(t *testing.T, revision int64) *PolicySnapshot {
	t.Helper()
	stamp := time.Now()
	s, err := NewSnapshot(SnapshotIdentity{TenantID: "tenant", ActorKeyID: "key", PolicyID: "policy", VersionID: "version", Revision: revision, PublishedAt: stamp.Add(-time.Second), LoadedAt: stamp, ValidUntil: stamp.Add(MaxFreshness)}, PolicySpec{Aliases: []string{"alias"}, AllowedProviders: []string{"provider"}, Candidates: []Candidate{{EndpointID: "endpoint"}}, Spending: &Spending{MaxRequestMicros: 100}}, []ProviderTarget{{Target: inference.Target{Identity: inference.Identity{EndpointID: "endpoint"}, CredentialRef: "secret://sensitive"}}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func TestSnapshotImmutabilityAndRedaction(t *testing.T) {
	s := sample(t, 1)
	spec := s.Spec()
	spec.Aliases[0] = "tampered"
	spec.Candidates[0].EndpointID = "other"
	spec.Spending.MaxRequestMicros = 0
	targets := s.Targets()
	targets[0].Target.CredentialRef = "changed"
	if s.Spec().Aliases[0] != "alias" || s.Spec().Spending.MaxRequestMicros != 100 || s.Spec().Candidates[0].EndpointID != "endpoint" || s.Targets()[0].Target.CredentialRef != "secret://sensitive" {
		t.Fatal("snapshot mutable")
	}
	data, _ := json.Marshal(s)
	if strings.Contains(string(data), "sensitive") || strings.Contains(fmt.Sprintf("%+v %#v", s, s), "sensitive") {
		t.Fatal("snapshot leaked internal data")
	}
	if s.Fresh(s.Identity().ValidUntil) || s.Fresh(s.Identity().LoadedAt.Add(-time.Nanosecond)) {
		t.Fatal("bad freshness boundary")
	}
}
func TestAtomicReplacementAndBoundedCache(t *testing.T) {
	m, _ := NewMemory(1)
	s := sample(t, 1)
	if err := m.Put(s); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Get("other", "key", "policy", time.Now()); err == nil {
		t.Fatal("cross-tenant cache")
	}
	if _, err := m.Get("tenant", "other", "policy", time.Now()); err == nil {
		t.Fatal("cross-key cache")
	}
	if _, err := m.Get("tenant", "key", "missing", time.Now()); err == nil {
		t.Fatal("missing accepted")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 1000 {
				snap, err := m.Get("tenant", "key", "policy", time.Now())
				if err != nil || snap.Spec().Aliases[0] != "alias" || len(snap.Targets()) != 1 {
					t.Error("partial snapshot")
				}
			}
		})
	}
	for revision := int64(2); revision <= 50; revision++ {
		if err := m.Put(sample(t, revision)); err != nil {
			t.Fatal(err)
		}
	}
	wg.Wait()
	if err := m.Put(s); err == nil {
		t.Fatal("cache regression")
	}
	other := sample(t, 51)
	other.identity.PolicyID = "second"
	if err := m.Put(other); err == nil {
		t.Fatal("unbounded cache")
	}
}
