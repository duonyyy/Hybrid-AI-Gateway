// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/store.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Persist provider/model/endpoint/pricing records and resolve historical versions.
//
// Boundaries / invariants:
// Use scoped queries; avoid destructive removal of referenced history.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test real DB constraints and deactivation history.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/catalog/db"
)

var ErrConflict = errors.New("catalog revision or identity conflict")

const firstPage = "00000000-0000-0000-0000-000000000000"

type Store struct {
	tenants  *tenant.Store
	security *Security
}

func NewStore(tenants *tenant.Store, security *Security) (*Store, error) {
	if tenants == nil || security == nil {
		return nil, tenant.ErrInvalid
	}
	return &Store{tenants, security}, nil
}
func CheckDatabase(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var count int
	err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='catalog' AND c.relname IN ('providers','credential_refs','models','model_versions','endpoints','pricing')
 AND c.relkind='r' AND c.relrowsecurity AND c.relforcerowsecurity AND NOT pg_has_role(current_user,c.relowner,'MEMBER')`).Scan(&count)
	if err != nil || count != 6 {
		return tenant.ErrUnavailable
	}
	return nil
}
func storageError(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return tenant.ErrNotFound
	}
	var p *pgconn.PgError
	if errors.As(err, &p) {
		switch p.Code {
		case "23505":
			return ErrConflict
		case "23503", "23514", "22P02", "22003":
			return tenant.ErrInvalid
		}
	}
	return tenant.ErrUnavailable
}
func nullID(id string) *string {
	if id == "" {
		return nil
	}
	return &id
}
func stringID(id *string) string {
	if id == nil {
		return ""
	}
	return *id
}
func pageID(after string) (string, error) {
	if after == "" {
		return firstPage, nil
	}
	if !tenant.ValidID(after) {
		return "", tenant.ErrInvalid
	}
	return after, nil
}

// The persisted M2 schema predates the canonical API spelling. Keep writes in
// that storage format so correcting M1 JSON names does not invalidate DB checks.
func marshalCaps(c inference.Capabilities) []byte {
	raw, _ := json.Marshal(map[string]any{
		"chat": c.Chat, "embeddings": c.Embeddings, "streaming": c.Streaming,
		"images": c.Images, "audio": c.Audio, "tools": c.Tools,
		"structured__output": c.StructuredOutput, "sampling": c.Sampling, "stop": c.Stop,
		"embedding__dimensions": c.EmbeddingDimensions,
		"context__tokens":       c.ContextTokens, "max__output__tokens": c.MaxOutputTokens,
	})
	return raw
}
func parseCaps(raw []byte) inference.Capabilities {
	var c inference.Capabilities
	_ = json.Unmarshal(raw, &c)
	return c
}

func providerRow(r db.CatalogProvider) Provider {
	return Provider{r.ID, r.TenantID, r.Name, Kind(r.Kind), r.Active, r.Revision, r.CreatedAt.UTC()}
}
func credentialRow(r db.CatalogCredentialRef) CredentialReference {
	return CredentialReference{r.ID, r.TenantID, r.ProviderID, r.Reference, r.Active, r.Revision, r.CreatedAt.UTC()}
}
func modelRow(r db.CatalogModel) Model {
	return Model{r.ID, r.TenantID, r.ProviderID, stringID(r.ProjectID), r.Name, parseCaps(r.Capabilities), r.Visible, r.Active, r.Revision, r.CreatedAt.UTC()}
}
func versionRow(r db.CatalogModelVersion) ModelVersion {
	return ModelVersion{r.ID, r.TenantID, r.ProviderID, r.ModelID, r.Version, r.UpstreamModel, parseCaps(r.Capabilities), UsageReporting(r.UsageReporting), r.Active, r.Revision, r.CreatedAt.UTC()}
}
func endpointRow(r db.CatalogEndpoint) Endpoint {
	return Endpoint{r.ID, r.TenantID, r.ProviderID, r.ModelID, r.VersionID, stringID(r.CredentialID), r.BaseUrl, r.PolicyID, r.Region, r.CapacityDomain, parseCaps(r.Capabilities), UsageReporting(r.UsageReporting), r.Active, r.Revision, r.CreatedAt.UTC()}
}
func pricingRow(r db.CatalogPricing) Pricing {
	return Pricing{r.ID, r.TenantID, r.ModelID, r.VersionID, r.Version, r.Currency, r.UnitTokens, r.InputMicros, r.OutputMicros, r.CacheMicros, r.ReasoningMicros, r.EffectiveFrom.UTC(), r.Active, r.Revision, r.CreatedAt.UTC()}
}

func modelAccess(a tenant.AuthContext, m Model, scope string, write bool) error {
	project := m.ProjectID
	if !write && project == "" {
		project = a.ProjectID()
	}
	return a.Require(scope, a.TenantID(), project)
}

// Catalog audit metadata is derived from persisted IDs/revisions inside the
// same authorized transaction. No credential reference or request body is copied.
func (s *Store) write(ctx context.Context, a tenant.AuthContext, project, action, id string, fn func(context.Context, *db.Queries) error) error {
	details := tenant.AuditDetails{ProjectID: project}
	return s.tenants.AuthorizedTxWithAudit(ctx, a, tenant.ScopeCatalogWrite, project, "catalog."+action, id, func() tenant.AuditDetails { return details }, func(ctx context.Context, tx pgx.Tx) error {
		table := ""
		if action == "visibility" {
			table = "models"
		}
		for name, path := range map[string]string{"provider": "providers", "credential": "credential_refs", "model": "models", "version": "model_versions", "endpoint": "endpoints", "pricing": "pricing", "providers": "providers", "credentials": "credential_refs", "models": "models", "versions": "model_versions", "endpoints": "endpoints", "prices": "pricing"} {
			if strings.HasPrefix(action, name+".") || strings.TrimPrefix(action, "state.") == name {
				table = path
				break
			}
		}
		if table == "" {
			return tenant.ErrInvalid
		}
		var previous int64
		err := tx.QueryRow(ctx, "SELECT revision FROM catalog."+table+" WHERE tenant_id=$1 AND id=$2", a.TenantID(), id).Scan(&previous)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return storageError(err)
		}
		if err = fn(ctx, db.New(tx)); err != nil {
			return err
		}
		var current int64
		if err = tx.QueryRow(ctx, "SELECT revision FROM catalog."+table+" WHERE tenant_id=$1 AND id=$2", a.TenantID(), id).Scan(&current); err != nil {
			return storageError(err)
		}
		if previous > 0 {
			details.PreviousVersion = strconv.FormatInt(previous, 10)
		}
		details.NewVersion = strconv.FormatInt(current, 10)
		if table == "models" {
			var v *string
			if err = tx.QueryRow(ctx, "SELECT project_id FROM catalog.models WHERE tenant_id=$1 AND id=$2", a.TenantID(), id).Scan(&v); err != nil {
				return storageError(err)
			}
			details.ProjectID = stringID(v)
		}
		if table == "model_versions" || table == "endpoints" || table == "pricing" {
			var v *string
			if err = tx.QueryRow(ctx, "SELECT m.project_id FROM catalog."+table+" r JOIN catalog.models m ON m.tenant_id=r.tenant_id AND m.id=r.model_id WHERE r.tenant_id=$1 AND r.id=$2", a.TenantID(), id).Scan(&v); err != nil {
				return storageError(err)
			}
			details.ProjectID = stringID(v)
		}
		return nil
	})
}

func (s *Store) read(ctx context.Context, a tenant.AuthContext, scope string, fn func(context.Context, *db.Queries) error) error {
	return s.tenants.Read(ctx, a, scope, func(ctx context.Context, tx pgx.Tx) error { return fn(ctx, db.New(tx)) })
}

func (s *Store) CreateProvider(ctx context.Context, a tenant.AuthContext, name string, kind Kind) (Provider, error) {
	if !tenant.ValidName(name) || !kind.Valid() {
		return Provider{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return Provider{}, err
	}
	var result Provider
	err = s.write(ctx, a, "", "provider.create", id, func(ctx context.Context, q *db.Queries) error {
		row, err := q.CreateProvider(ctx, db.CreateProviderParams{TenantID: a.TenantID(), ID: id, Name: name, Kind: string(kind)})
		if err != nil {
			return storageError(err)
		}
		result = providerRow(row)
		return nil
	})
	if err != nil {
		return Provider{}, err
	}
	return result, nil
}
func (s *Store) CreateCredential(ctx context.Context, a tenant.AuthContext, providerID, reference string) (CredentialReference, error) {
	if !tenant.ValidID(providerID) || !validReference(a.TenantID(), providerID, reference) {
		return CredentialReference{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return CredentialReference{}, err
	}
	var result CredentialReference
	err = s.write(ctx, a, "", "credential.create", id, func(ctx context.Context, q *db.Queries) error {
		provider, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: providerID})
		if err != nil {
			return storageError(err)
		}
		if !provider.Active {
			return tenant.ErrForbidden
		}
		row, err := q.CreateCredential(ctx, db.CreateCredentialParams{TenantID: a.TenantID(), ID: id, ProviderID: providerID, Reference: reference})
		if err != nil {
			return storageError(err)
		}
		result = credentialRow(row)
		return nil
	})
	if err != nil {
		return CredentialReference{}, err
	}
	return result, nil
}
func adapterSupports(kind Kind, c inference.Capabilities) bool {
	if c.Audio && kind != Gemini {
		return false
	}
	return !(kind == Anthropic && c.Embeddings)
}
func (s *Store) CreateModel(ctx context.Context, a tenant.AuthContext, input Model) (Model, error) {
	if !tenant.ValidID(input.ProviderID) || (input.ProjectID != "" && !tenant.ValidID(input.ProjectID)) || !tenant.ValidName(input.Name) || !ValidCapabilities(input.Capabilities) {
		return Model{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return Model{}, err
	}
	var result Model
	err = s.write(ctx, a, input.ProjectID, "model.create", id, func(ctx context.Context, q *db.Queries) error {
		provider, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: input.ProviderID})
		if err != nil {
			return storageError(err)
		}
		if !provider.Active {
			return tenant.ErrForbidden
		}
		if !adapterSupports(Kind(provider.Kind), input.Capabilities) {
			return tenant.ErrInvalid
		}
		row, err := q.CreateModel(ctx, db.CreateModelParams{TenantID: a.TenantID(), ID: id, ProviderID: input.ProviderID, ProjectID: nullID(input.ProjectID), Name: input.Name, Capabilities: marshalCaps(input.Capabilities), Visible: input.Visible})
		if err != nil {
			return storageError(err)
		}
		result = modelRow(row)
		return nil
	})
	if err != nil {
		return Model{}, err
	}
	return result, nil
}
func (s *Store) CreateVersion(ctx context.Context, a tenant.AuthContext, input ModelVersion) (ModelVersion, error) {
	if !tenant.ValidID(input.ModelID) || !validVersionLabel(input.Version) || !validUpstreamModel(input.UpstreamModel) || !ValidCapabilities(input.Capabilities) || !input.UsageReporting.Valid() {
		return ModelVersion{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return ModelVersion{}, err
	}
	var result ModelVersion
	err = s.write(ctx, a, a.ProjectID(), "version.create", id, func(ctx context.Context, q *db.Queries) error {
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: input.ModelID})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
			return err
		}
		p, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: m.ProviderID})
		if err != nil {
			return storageError(err)
		}
		if !m.Active || !p.Active {
			return tenant.ErrForbidden
		}
		if !CompatibleCapabilities(parseCaps(m.Capabilities), input.Capabilities) || !adapterSupports(Kind(p.Kind), input.Capabilities) {
			return tenant.ErrInvalid
		}
		row, err := q.CreateVersion(ctx, db.CreateVersionParams{TenantID: a.TenantID(), ID: id, ProviderID: m.ProviderID, ModelID: m.ID, Version: input.Version, UpstreamModel: input.UpstreamModel, Capabilities: marshalCaps(input.Capabilities), UsageReporting: string(input.UsageReporting)})
		if err != nil {
			return storageError(err)
		}
		result = versionRow(row)
		return nil
	})
	if err != nil {
		return ModelVersion{}, err
	}
	return result, nil
}
func (s *Store) CreateEndpoint(ctx context.Context, a tenant.AuthContext, input Endpoint) (Endpoint, error) {
	if !tenant.ValidID(input.VersionID) || !identifier(input.Region) || !identifier(input.CapacityDomain) || !input.UsageReporting.Valid() || !ValidCapabilities(input.Capabilities) || (input.CredentialID != "" && !tenant.ValidID(input.CredentialID)) {
		return Endpoint{}, tenant.ErrInvalid
	}
	var kind Kind
	err := s.read(ctx, a, tenant.ScopeCatalogWrite, func(ctx context.Context, q *db.Queries) error {
		v, err := q.GetVersion(ctx, db.GetVersionParams{TenantID: a.TenantID(), ID: input.VersionID})
		if err != nil {
			return storageError(err)
		}
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: v.ModelID})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
			return err
		}
		p, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: v.ProviderID})
		if err != nil {
			return storageError(err)
		}
		kind = Kind(p.Kind)
		return nil
	})
	if err != nil {
		return Endpoint{}, err
	}
	base, err := s.security.ValidateRegistration(ctx, a.TenantID(), kind, input.PolicyID, input.BaseURL)
	if err != nil {
		return Endpoint{}, err
	}
	id, err := tenant.NewID()
	if err != nil {
		return Endpoint{}, err
	}
	var result Endpoint
	err = s.write(ctx, a, a.ProjectID(), "endpoint.create", id, func(ctx context.Context, q *db.Queries) error {
		v, err := q.GetVersion(ctx, db.GetVersionParams{TenantID: a.TenantID(), ID: input.VersionID})
		if err != nil {
			return storageError(err)
		}
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: v.ModelID})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
			return err
		}
		p, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: v.ProviderID})
		if err != nil {
			return storageError(err)
		}
		if !m.Active || !v.Active || !p.Active {
			return tenant.ErrForbidden
		}
		if !CompatibleCapabilities(parseCaps(v.Capabilities), input.Capabilities) {
			return tenant.ErrInvalid
		}
		if input.CredentialID != "" {
			ref, err := q.GetCredential(ctx, db.GetCredentialParams{TenantID: a.TenantID(), ID: input.CredentialID})
			if err != nil {
				return storageError(err)
			}
			if !ref.Active || ref.ProviderID != p.ID {
				return tenant.ErrForbidden
			}
		} else if kind == OpenAI || kind == Anthropic || kind == Gemini {
			return tenant.ErrInvalid
		}
		if v.UsageReporting == string(UsageUnavailable) && input.UsageReporting != UsageUnavailable {
			return tenant.ErrInvalid
		}
		row, err := q.CreateEndpoint(ctx, db.CreateEndpointParams{TenantID: a.TenantID(), ID: id, ProviderID: p.ID, ModelID: m.ID, VersionID: v.ID, CredentialID: nullID(input.CredentialID), BaseUrl: base, PolicyID: input.PolicyID, Region: input.Region, CapacityDomain: input.CapacityDomain, Capabilities: marshalCaps(input.Capabilities), UsageReporting: string(input.UsageReporting)})
		if err != nil {
			return storageError(err)
		}
		result = endpointRow(row)
		return nil
	})
	if err != nil {
		return Endpoint{}, err
	}
	return result, nil
}
func (s *Store) CreatePricing(ctx context.Context, a tenant.AuthContext, input Pricing) (Pricing, error) {
	if !tenant.ValidID(input.VersionID) || !input.Valid() {
		return Pricing{}, tenant.ErrInvalid
	}
	id, err := tenant.NewID()
	if err != nil {
		return Pricing{}, err
	}
	var result Pricing
	err = s.write(ctx, a, a.ProjectID(), "pricing.create", id, func(ctx context.Context, q *db.Queries) error {
		v, err := q.GetVersion(ctx, db.GetVersionParams{TenantID: a.TenantID(), ID: input.VersionID})
		if err != nil {
			return storageError(err)
		}
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: v.ModelID})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
			return err
		}
		if !m.Active || !v.Active {
			return tenant.ErrForbidden
		}
		row, err := q.CreatePricing(ctx, db.CreatePricingParams{TenantID: a.TenantID(), ID: id, ModelID: m.ID, VersionID: v.ID, Version: input.Version, Currency: input.Currency, UnitTokens: input.UnitTokens, InputMicros: input.InputMicros, OutputMicros: input.OutputMicros, CacheMicros: input.CacheMicros, ReasoningMicros: input.ReasoningMicros, EffectiveFrom: input.EffectiveFrom.UTC()})
		if err != nil {
			return storageError(err)
		}
		result = pricingRow(row)
		return nil
	})
	if err != nil {
		return Pricing{}, err
	}
	return result, nil
}
