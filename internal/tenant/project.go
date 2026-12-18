// FILE SPECIFICATION — L2 STANDARD
// Path: internal/tenant/project.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Define project identity and parent tenant ownership rules.
//
// Boundaries / invariants:
// No cross-tenant references or implicit global scope.
//
// Dependency boundary:
// Scoped identity contracts and PostgreSQL persistence; no global tenant state.
//
// Verification expectations:
// Test ownership and invalid project mapping.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package tenant

import (
	"context"
	"github.com/jackc/pgx/v5"
	db "hybrid-ai-gateway/queries/identity/db"
	"time"
)

type Project struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"tenant_id"`
	Name      string    `json:"name"`
	Active    bool      `json:"active"`
	CreatedAt time.Time `json:"created_at"`
}

func projectFromRow(r db.IdentityProject) Project {
	return Project{r.ID, r.TenantID, r.Name, r.Active, r.CreatedAt.UTC()}
}
func (s *Store) CreateProject(ctx context.Context, a AuthContext, name string) (Project, error) {
	if !ValidName(name) {
		return Project{}, ErrInvalid
	}
	id, err := NewID()
	if err != nil {
		return Project{}, err
	}
	var result Project
	err = s.AuthorizedTx(ctx, a, ScopeProjectsWrite, "", "project.create", id, func(ctx context.Context, tx pgx.Tx) error {
		row, err := db.New(tx).CreateProject(ctx, db.CreateProjectParams{TenantID: a.TenantID(), ID: id, Name: name})
		if err != nil {
			return databaseError(err)
		}
		result = projectFromRow(row)
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return result, nil
}
func (s *Store) ListProjects(ctx context.Context, a AuthContext) ([]Project, error) {
	result := []Project{}
	err := s.Read(ctx, a, ScopeRead, func(ctx context.Context, tx pgx.Tx) error {
		var filter *string
		if a.ProjectID() != "" {
			v := a.ProjectID()
			filter = &v
		}
		rows, err := db.New(tx).ListProjects(ctx, db.ListProjectsParams{TenantID: a.TenantID(), ProjectID: filter})
		if err != nil {
			return databaseError(err)
		}
		for _, row := range rows {
			result = append(result, projectFromRow(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}
func (s *Store) UpdateProject(ctx context.Context, a AuthContext, id, name string, active bool) (Project, error) {
	if !ValidID(id) || !ValidName(name) {
		return Project{}, ErrInvalid
	}
	var result Project
	err := s.AuthorizedTx(ctx, a, ScopeProjectsWrite, id, "project.update", id, func(ctx context.Context, tx pgx.Tx) error {
		row, err := db.New(tx).UpdateProject(ctx, db.UpdateProjectParams{TenantID: a.TenantID(), ID: id, Name: name, Active: active})
		if err != nil {
			return databaseError(err)
		}
		result = projectFromRow(row)
		return nil
	})
	if err != nil {
		return Project{}, err
	}
	return result, nil
}
