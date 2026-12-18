// FILE SPECIFICATION — L2 STANDARD
// Path: internal/configuration/snapshot.go
// Milestone: M2
// Owner: M2-T03
//
// Purpose / responsibilities:
// Provide immutable published policy/catalog snapshot consumption and freshness semantics.
//
// Boundaries / invariants:
// No mutable shared request state; fail closed on stale/unknown authorization.
//
// Dependency boundary:
// Read-only versioned governance/catalog data; no execution or dispatch ownership.
//
// Contract:
// Published versioned data -> immutable snapshot with explicit freshness/revocation semantics.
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
	"errors"
	"hybrid-ai-gateway/internal/inference"
	"slices"
	"sync"
	"sync/atomic"
	"time"
)

var ErrSnapshot = errors.New("missing, stale or inconsistent policy snapshot")

const MaxFreshness = 30 * time.Second

// Money is exact integer millionths of the currency unit. This contract performs
// no reservation, balance query, accounting or settlement.
type Spending struct {
	Currency         string `json:"currency"`
	MaxRequestMicros int64  `json:"max_request_micros"`
	MaxPeriodMicros  int64  `json:"max_period_micros"`
	PeriodSeconds    int64  `json:"period_seconds"`
}
type Candidate struct {
	ProviderID     string `json:"provider_id"`
	ModelID        string `json:"model_id"`
	ModelVersionID string `json:"model_version_id"`
	EndpointID     string `json:"endpoint_id"`
	PricingID      string `json:"pricing_id"`
}
type PolicySpec struct {
	Aliases              []string               `json:"aliases"`
	AllowedProviders     []string               `json:"allowed_providers"`
	AllowedModels        []string               `json:"allowed_models"`
	AllowedEndpoints     []string               `json:"allowed_endpoints"`
	Candidates           []Candidate            `json:"candidates"`
	LocalOnly            bool                   `json:"local_only"`
	AllowCloud           bool                   `json:"allow_cloud"`
	Regions              []string               `json:"regions"`
	RequiredCapabilities inference.Capabilities `json:"required_capabilities"`
	Strategies           []string               `json:"strategies"`
	FallbackEndpoints    []string               `json:"fallback_endpoints"`
	Spending             *Spending              `json:"spending,omitempty"`
}

func (s PolicySpec) Clone() PolicySpec {
	s.Aliases = slices.Clone(s.Aliases)
	s.AllowedProviders = slices.Clone(s.AllowedProviders)
	s.AllowedModels = slices.Clone(s.AllowedModels)
	s.AllowedEndpoints = slices.Clone(s.AllowedEndpoints)
	s.Candidates = slices.Clone(s.Candidates)
	s.Regions = slices.Clone(s.Regions)
	s.Strategies = slices.Clone(s.Strategies)
	s.FallbackEndpoints = slices.Clone(s.FallbackEndpoints)
	if s.Spending != nil {
		x := *s.Spending
		s.Spending = &x
	}
	return s
}

type SnapshotIdentity struct {
	TenantID       string    `json:"tenant_id"`
	ProjectID      string    `json:"project_id,omitempty"`
	ActorKeyID     string    `json:"-"`
	PolicyID       string    `json:"policy_id"`
	VersionID      string    `json:"version_id"`
	Revision       int64     `json:"revision"`
	PolicyEpoch    int64     `json:"policy_epoch"`
	PrincipalEpoch int64     `json:"-"`
	Digest         [32]byte  `json:"-"`
	PublishedAt    time.Time `json:"published_at"`
	LoadedAt       time.Time `json:"loaded_at"`
	ValidUntil     time.Time `json:"valid_until"`
}
type ProviderTarget struct {
	Target    inference.Target `json:"-"`
	PricingID string           `json:"pricing_id"`
	Local     bool             `json:"local"`
}

// PolicySnapshot never exports its backing storage. Target is the canonical M1
// inference.Target, not a parallel provider/capability or dispatch model.
type PolicySnapshot struct {
	identity SnapshotIdentity
	spec     PolicySpec
	targets  []ProviderTarget
}

func NewSnapshot(id SnapshotIdentity, spec PolicySpec, targets []ProviderTarget) (*PolicySnapshot, error) {
	if id.TenantID == "" || id.ActorKeyID == "" || id.PolicyID == "" || id.VersionID == "" || id.Revision < 1 || len(targets) == 0 || id.PublishedAt.IsZero() || id.LoadedAt.Before(id.PublishedAt) || !id.ValidUntil.After(id.LoadedAt) || id.ValidUntil.Sub(id.LoadedAt) > MaxFreshness {
		return nil, ErrSnapshot
	}
	return &PolicySnapshot{id, spec.Clone(), slices.Clone(targets)}, nil
}
func (s *PolicySnapshot) Identity() SnapshotIdentity {
	if s == nil {
		return SnapshotIdentity{}
	}
	return s.identity
}
func (s *PolicySnapshot) Spec() PolicySpec {
	if s == nil {
		return PolicySpec{}
	}
	return s.spec.Clone()
}
func (s *PolicySnapshot) Targets() []ProviderTarget {
	if s == nil {
		return nil
	}
	return slices.Clone(s.targets)
}
func (s *PolicySnapshot) Fresh(now time.Time) bool {
	return s != nil && !now.Before(s.identity.LoadedAt) && now.Before(s.identity.ValidUntil)
}
func (*PolicySnapshot) String() string {
	return "immutable policy snapshot [INTERNAL DETAILS REDACTED]"
}
func (s *PolicySnapshot) GoString() string { return s.String() }

// Snapshots are process-internal; accidental JSON exposure returns no metadata.
func (*PolicySnapshot) MarshalJSON() ([]byte, error) { return []byte(`{}`), nil }

type Cache interface {
	Put(*PolicySnapshot) error
	Get(tenantID, keyID, policyID string, now time.Time) (*PolicySnapshot, error)
}
type cacheKey struct{ tenant, key, policy string }
type Memory struct {
	mu      sync.RWMutex
	entries map[cacheKey]*atomic.Pointer[PolicySnapshot]
	limit   int
}

func NewMemory(limit int) (*Memory, error) {
	if limit < 1 || limit > 10000 {
		return nil, ErrSnapshot
	}
	return &Memory{entries: make(map[cacheKey]*atomic.Pointer[PolicySnapshot]), limit: limit}, nil
}
func (m *Memory) Put(s *PolicySnapshot) error {
	if s == nil || !s.Fresh(time.Now()) {
		return ErrSnapshot
	}
	id := s.identity
	k := cacheKey{id.TenantID, id.ActorKeyID, id.PolicyID}
	m.mu.Lock()
	defer m.mu.Unlock()
	entry := m.entries[k]
	if entry == nil {
		if len(m.entries) >= m.limit {
			for key, v := range m.entries {
				if !v.Load().Fresh(time.Now()) {
					delete(m.entries, key)
				}
			}
		}
		if len(m.entries) >= m.limit {
			return ErrSnapshot
		}
		entry = &atomic.Pointer[PolicySnapshot]{}
		m.entries[k] = entry
	}
	old := entry.Load()
	if old != nil && (old.identity.Revision > id.Revision || old.identity.Revision == id.Revision && old.identity.LoadedAt.After(id.LoadedAt)) {
		return ErrSnapshot
	}
	entry.Store(s)
	return nil
}
func (m *Memory) Get(t, k, p string, now time.Time) (*PolicySnapshot, error) {
	m.mu.RLock()
	e := m.entries[cacheKey{t, k, p}]
	m.mu.RUnlock()
	if e == nil {
		return nil, ErrSnapshot
	}
	s := e.Load()
	if actual := time.Now(); actual.After(now) {
		now = actual
	}
	if !s.Fresh(now) {
		return nil, ErrSnapshot
	}
	return s, nil
}
