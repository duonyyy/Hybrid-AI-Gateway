// M2-T02 — authorized registry reads, optimistic state changes and history.
package catalog

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/catalog/db"
)

type Resource string

const (
	Providers   Resource = "providers"
	Credentials Resource = "credentials"
	Models      Resource = "models"
	Versions    Resource = "versions"
	Endpoints   Resource = "endpoints"
	Prices      Resource = "pricing"
)

func validResource(r Resource) bool {
	switch r {
	case Providers, Credentials, Models, Versions, Endpoints, Prices:
		return true
	}
	return false
}

type Page struct {
	Data      []any  `json:"data"`
	NextAfter string `json:"next_after,omitempty"`
	Limit     int    `json:"limit"`
}

func (s *Store) List(ctx context.Context, a tenant.AuthContext, resource Resource, parentID, after string) (Page, error) {
	cursor, err := pageID(after)
	if err != nil || !validResource(resource) {
		return Page{}, tenant.ErrInvalid
	}
	result := Page{Data: []any{}, Limit: 100}
	err = s.read(ctx, a, tenant.ScopeCatalogRead, func(ctx context.Context, q *db.Queries) error {
		switch resource {
		case Providers:
			if err := a.Require(tenant.ScopeCatalogRead, a.TenantID(), ""); err != nil {
				return err
			}
			rows, err := q.ListProvider(ctx, db.ListProviderParams{TenantID: a.TenantID(), AfterID: cursor})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				result.Data = append(result.Data, providerRow(r))
				result.NextAfter = r.ID
			}
		case Credentials:
			if err := a.Require(tenant.ScopeCatalogRead, a.TenantID(), ""); err != nil {
				return err
			}
			rows, err := q.ListCredential(ctx, db.ListCredentialParams{TenantID: a.TenantID(), AfterID: cursor})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				result.Data = append(result.Data, credentialRow(r))
				result.NextAfter = r.ID
			}
		case Models:
			rows, err := q.ListModels(ctx, db.ListModelsParams{TenantID: a.TenantID(), AfterID: cursor, ProjectID: nullID(a.ProjectID())})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				result.Data = append(result.Data, modelRow(r))
				result.NextAfter = r.ID
			}
		case Versions:
			if !tenant.ValidID(parentID) {
				return tenant.ErrInvalid
			}
			m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: parentID})
			if err != nil {
				return storageError(err)
			}
			if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogRead, false); err != nil {
				return err
			}
			rows, err := q.ListVersions(ctx, db.ListVersionsParams{TenantID: a.TenantID(), ModelID: m.ID, AfterID: cursor})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				result.Data = append(result.Data, versionRow(r))
				result.NextAfter = r.ID
			}
		case Endpoints:
			rows, err := q.ListEndpoint(ctx, db.ListEndpointParams{TenantID: a.TenantID(), AfterID: cursor, ProjectID: nullID(a.ProjectID())})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: r.ModelID})
				if err != nil {
					return storageError(err)
				}
				if modelAccess(a, modelRow(m), tenant.ScopeCatalogRead, false) == nil {
					result.Data = append(result.Data, endpointRow(r))
				}
				result.NextAfter = r.ID
			}
		case Prices:
			rows, err := q.ListPricing(ctx, db.ListPricingParams{TenantID: a.TenantID(), AfterID: cursor, ProjectID: nullID(a.ProjectID())})
			if err != nil {
				return storageError(err)
			}
			for _, r := range rows {
				m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: r.ModelID})
				if err != nil {
					return storageError(err)
				}
				if modelAccess(a, modelRow(m), tenant.ScopeCatalogRead, false) == nil {
					result.Data = append(result.Data, pricingRow(r))
				}
				result.NextAfter = r.ID
			}
		}
		// A continuation cursor may lead to an empty terminal page. It never causes
		// rows to be skipped, including pages filtered by project authorization.
		return nil
	})
	if err != nil {
		return Page{}, err
	}
	return result, nil
}

// VisibleModel is the entire public model surface. No provider/endpoint IDs,
// URLs, regions, capacity domains, credentials or secret references are exposed.
type VisibleModel struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Name    string `json:"name"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

func (s *Store) ListVisible(ctx context.Context, a tenant.AuthContext, after string) ([]VisibleModel, string, error) {
	cursor, err := pageID(after)
	if err != nil {
		return nil, "", err
	}
	result := []VisibleModel{}
	next := ""
	err = s.read(ctx, a, tenant.ScopeInference, func(ctx context.Context, q *db.Queries) error {
		rows, err := q.ListVisibleModels(ctx, db.ListVisibleModelsParams{TenantID: a.TenantID(), AfterID: cursor, ProjectID: nullID(a.ProjectID())})
		if err != nil {
			return storageError(err)
		}
		for _, r := range rows {
			result = append(result, VisibleModel{r.ID, "model", r.Name, r.CreatedAt.Unix(), "tenant"})
			next = r.ID
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	return result, next, nil
}

func (s *Store) SetActive(ctx context.Context, a tenant.AuthContext, resource Resource, id string, revision int64, active bool) (any, error) {
	if !validResource(resource) || !tenant.ValidID(id) || revision < 1 {
		return nil, tenant.ErrInvalid
	}
	var result any
	project := a.ProjectID()
	if resource == Providers || resource == Credentials {
		project = ""
	}
	err := s.write(ctx, a, project, "state."+string(resource), id, func(ctx context.Context, q *db.Queries) error {
		modelID := ""
		switch resource {
		case Models:
			modelID = id
		case Versions:
			r, err := q.GetVersion(ctx, db.GetVersionParams{TenantID: a.TenantID(), ID: id})
			if err != nil {
				return storageError(err)
			}
			modelID = r.ModelID
		case Endpoints:
			r, err := q.GetEndpoint(ctx, db.GetEndpointParams{TenantID: a.TenantID(), ID: id})
			if err != nil {
				return storageError(err)
			}
			modelID = r.ModelID
		case Prices:
			r, err := q.GetPricing(ctx, db.GetPricingParams{TenantID: a.TenantID(), ID: id})
			if err != nil {
				return storageError(err)
			}
			modelID = r.ModelID
		}
		if modelID != "" {
			m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: modelID})
			if err != nil {
				return storageError(err)
			}
			if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
				return err
			}
		}
		var err error
		switch resource {
		case Providers:
			r, e := q.SetProviderActive(ctx, db.SetProviderActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = providerRow(r)
		case Credentials:
			r, e := q.SetCredentialActive(ctx, db.SetCredentialActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = credentialRow(r)
		case Models:
			r, e := q.SetModelActive(ctx, db.SetModelActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = modelRow(r)
		case Versions:
			r, e := q.SetVersionActive(ctx, db.SetVersionActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = versionRow(r)
		case Endpoints:
			r, e := q.SetEndpointActive(ctx, db.SetEndpointActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = endpointRow(r)
		case Prices:
			r, e := q.SetPricingActive(ctx, db.SetPricingActiveParams{TenantID: a.TenantID(), ID: id, Revision: revision, Active: active})
			err = e
			result = pricingRow(r)
		}
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
		return storageError(err)
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Store) SetVisibility(ctx context.Context, a tenant.AuthContext, id string, revision int64, visible bool) (Model, error) {
	if !tenant.ValidID(id) || revision < 1 {
		return Model{}, tenant.ErrInvalid
	}
	var result Model
	err := s.write(ctx, a, a.ProjectID(), "visibility", id, func(ctx context.Context, q *db.Queries) error {
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: id})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogWrite, true); err != nil {
			return err
		}
		row, err := q.SetModelVisibility(ctx, db.SetModelVisibilityParams{TenantID: a.TenantID(), ID: id, Revision: revision, Visible: visible})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrConflict
		}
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
func (s *Store) HistoricalPricing(ctx context.Context, a tenant.AuthContext, id string) (Pricing, error) {
	if !tenant.ValidID(id) {
		return Pricing{}, tenant.ErrInvalid
	}
	var result Pricing
	err := s.read(ctx, a, tenant.ScopeCatalogRead, func(ctx context.Context, q *db.Queries) error {
		row, err := q.GetPricing(ctx, db.GetPricingParams{TenantID: a.TenantID(), ID: id})
		if err != nil {
			return storageError(err)
		}
		m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: row.ModelID})
		if err != nil {
			return storageError(err)
		}
		if err = modelAccess(a, modelRow(m), tenant.ScopeCatalogRead, false); err != nil {
			return err
		}
		result = pricingRow(row)
		return nil
	})
	if err != nil {
		return Pricing{}, err
	}
	return result, nil
}
func (s *Store) ResolveTarget(ctx context.Context, a tenant.AuthContext, id string, historical bool) (ResolvedTarget, error) {
	scope := tenant.ScopeInference
	if historical {
		scope = tenant.ScopeCatalogRead
	}
	var result ResolvedTarget
	err := s.tenants.Read(ctx, a, scope, func(ctx context.Context, tx pgx.Tx) error {
		var err error
		result, err = s.resolveTargetTx(ctx, tx, a, id, scope, historical)
		return err
	})
	return result, err
}

// ResolvePolicyTargetTx reuses catalog ownership and activation checks in a
// transaction whose caller holds the tenant lock and has revalidated the actor.
func (s *Store) ResolvePolicyTargetTx(ctx context.Context, tx pgx.Tx, a tenant.AuthContext, id, scope string) (ResolvedTarget, bool, error) {
	if scope != tenant.ScopePolicyRead && scope != tenant.ScopePolicyWrite && scope != tenant.ScopeInference {
		return ResolvedTarget{}, false, tenant.ErrForbidden
	}
	r, err := s.resolveTargetTx(ctx, tx, a, id, scope, false)
	if err != nil {
		return r, false, err
	}
	guard, err := s.security.Bind(a.TenantID(), r.Provider.Kind, r.Endpoint.PolicyID, r.Endpoint.BaseURL)
	if err != nil {
		return ResolvedTarget{}, false, err
	}
	return r, guard.rule.Local, nil
}
func (s *Store) resolveTargetTx(ctx context.Context, tx pgx.Tx, a tenant.AuthContext, id, scope string, historical bool) (ResolvedTarget, error) {
	if tx == nil || !tenant.ValidID(id) {
		return ResolvedTarget{}, tenant.ErrInvalid
	}
	if err := a.Require(scope, a.TenantID(), a.ProjectID()); err != nil {
		return ResolvedTarget{}, err
	}
	q := db.New(tx)
	e, err := q.GetEndpoint(ctx, db.GetEndpointParams{TenantID: a.TenantID(), ID: id})
	if err != nil {
		return ResolvedTarget{}, storageError(err)
	}
	v, err := q.GetVersion(ctx, db.GetVersionParams{TenantID: a.TenantID(), ID: e.VersionID})
	if err != nil {
		return ResolvedTarget{}, storageError(err)
	}
	m, err := q.GetModel(ctx, db.GetModelParams{TenantID: a.TenantID(), ID: e.ModelID})
	if err != nil {
		return ResolvedTarget{}, storageError(err)
	}
	if err = modelAccess(a, modelRow(m), scope, false); err != nil {
		return ResolvedTarget{}, err
	}
	p, err := q.GetProvider(ctx, db.GetProviderParams{TenantID: a.TenantID(), ID: e.ProviderID})
	if err != nil {
		return ResolvedTarget{}, storageError(err)
	}
	credential := CredentialReference{}
	if e.CredentialID != nil {
		c, err := q.GetCredential(ctx, db.GetCredentialParams{TenantID: a.TenantID(), ID: *e.CredentialID})
		if err != nil {
			return ResolvedTarget{}, storageError(err)
		}
		credential = credentialRow(c)
	}
	if !historical && (!m.Visible || !m.Active || !v.Active || !p.Active || !e.Active || e.CredentialID != nil && !credential.Active) {
		return ResolvedTarget{}, tenant.ErrForbidden
	}
	result := ResolvedTarget{Provider: providerRow(p), Model: modelRow(m), Version: versionRow(v), Endpoint: endpointRow(e), Credential: credential}
	result.Target = inference.Target{Identity: inference.Identity{ProviderID: p.ID, ModelID: m.ID, Version: v.ID, EndpointID: e.ID}, ModelCapabilities: inference.EffectiveCapabilities(parseCaps(m.Capabilities), parseCaps(v.Capabilities)), EndpointCapabilities: parseCaps(e.Capabilities), CredentialRef: credential.Reference, Region: e.Region, CapacityDomain: e.CapacityDomain}
	return result, nil
}
