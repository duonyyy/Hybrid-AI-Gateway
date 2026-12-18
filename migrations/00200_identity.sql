-- FILE SPECIFICATION — L2 STANDARD
-- Path: migrations/00200_identity.sql
-- Milestone: M2
-- Owner: M2-T01
--
-- Purpose / responsibilities:
-- Create tenant, project and key schema with tenant-safe references and RLS.
--
-- Boundaries / invariants:
-- No plaintext keys or app role ownership.
--
-- Dependency boundary:
-- Approved schema sequence, Goose and role grants; do not require future milestones to migrate active schema.
--
-- Verification expectations:
-- Test missing context, cross-tenant references and role restrictions.
--
-- Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
-- Task prerequisites: M0-T04
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- +goose Up
-- Roles have no passwords and cannot log in. Provision separate runtime and
-- operator LOGIN roles outside migrations; grant only the appropriate group.
-- +goose StatementBegin
DO $$
BEGIN
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_app') THEN
  CREATE ROLE hgw_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_identity_owner') THEN
  CREATE ROLE hgw_identity_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_identity_lookup') THEN
  CREATE ROLE hgw_identity_lookup NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_identity_bootstrap') THEN
  CREATE ROLE hgw_identity_bootstrap NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF EXISTS (SELECT FROM pg_roles WHERE rolname IN ('hgw_app','hgw_identity_owner','hgw_identity_lookup','hgw_identity_bootstrap')
            AND (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolcanlogin OR rolreplication)) THEN
  RAISE EXCEPTION 'unsafe existing identity role';
 END IF;
 IF pg_has_role('hgw_app','hgw_identity_owner','MEMBER') OR pg_has_role('hgw_app','hgw_identity_lookup','MEMBER')
 OR pg_has_role('hgw_app','hgw_identity_bootstrap','MEMBER') THEN
  RAISE EXCEPTION 'unsafe identity role membership';
 END IF;
END $$;
-- +goose StatementEnd
CREATE SCHEMA identity AUTHORIZATION hgw_identity_owner;
REVOKE ALL ON SCHEMA identity FROM PUBLIC;
GRANT USAGE ON SCHEMA identity TO hgw_app,hgw_identity_lookup,hgw_identity_bootstrap;

CREATE TABLE identity.tenants (
 id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
 active boolean NOT NULL DEFAULT true,
 revocation_epoch bigint NOT NULL DEFAULT 0 CHECK (revocation_epoch >= 0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
CREATE TABLE identity.projects (
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK (id <> '00000000-0000-0000-0000-000000000000'),
 name text NOT NULL CHECK (length(btrim(name)) BETWEEN 1 AND 200),
 active boolean NOT NULL DEFAULT true,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY (tenant_id,id)
);
CREATE TABLE identity.api_keys (
 id uuid PRIMARY KEY CHECK (id <> '00000000-0000-0000-0000-000000000000'),
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 project_id uuid,
 verifier bytea NOT NULL CHECK (octet_length(verifier)=32),
 scopes text[] NOT NULL CHECK (cardinality(scopes) BETWEEN 1 AND 5 AND
  scopes <@ ARRAY['identity:read','projects:write','keys:write','tenant:write','inference:invoke']::text[] AND array_position(scopes,NULL) IS NULL),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 expires_at timestamptz,
 revoked_at timestamptz,
 UNIQUE (tenant_id,id),
 FOREIGN KEY (tenant_id,project_id) REFERENCES identity.projects(tenant_id,id),
 CHECK (expires_at IS NULL OR expires_at > created_at)
);
CREATE INDEX api_keys_tenant_project ON identity.api_keys(tenant_id,project_id,id);
-- Commit markers are for acknowledgement recovery only, not an audit store.
CREATE TABLE identity.mutation_commits (
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 operation_id uuid NOT NULL,
 action text NOT NULL,
 resource_id uuid NOT NULL,
 PRIMARY KEY (tenant_id,operation_id)
);
ALTER TABLE identity.tenants OWNER TO hgw_identity_owner;
ALTER TABLE identity.projects OWNER TO hgw_identity_owner;
ALTER TABLE identity.api_keys OWNER TO hgw_identity_owner;
ALTER TABLE identity.mutation_commits OWNER TO hgw_identity_owner;
ALTER TABLE identity.tenants ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.tenants FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.projects ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.projects FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.api_keys ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.api_keys FORCE ROW LEVEL SECURITY;
ALTER TABLE identity.mutation_commits ENABLE ROW LEVEL SECURITY;
ALTER TABLE identity.mutation_commits FORCE ROW LEVEL SECURITY;

CREATE POLICY tenant_scope ON identity.tenants TO hgw_app
 USING (id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK (id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
CREATE POLICY tenant_scope ON identity.projects TO hgw_app
 USING (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
CREATE POLICY tenant_scope ON identity.api_keys TO hgw_app
 USING (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
CREATE POLICY tenant_scope ON identity.mutation_commits TO hgw_app
 USING (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK (tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
-- Only this non-login, non-owner role can SELECT pre-authentication rows.
CREATE POLICY lookup ON identity.tenants FOR SELECT TO hgw_identity_lookup USING (true);
CREATE POLICY lookup ON identity.projects FOR SELECT TO hgw_identity_lookup USING (true);
CREATE POLICY lookup ON identity.api_keys FOR SELECT TO hgw_identity_lookup USING (true);
GRANT SELECT ON identity.tenants,identity.projects,identity.api_keys TO hgw_identity_lookup;
GRANT SELECT ON identity.tenants,identity.projects,identity.api_keys,identity.mutation_commits TO hgw_app;
GRANT INSERT ON identity.projects,identity.api_keys,identity.mutation_commits TO hgw_app;
GRANT UPDATE(name,active) ON identity.tenants TO hgw_app;
GRANT UPDATE(name,active) ON identity.projects TO hgw_app;
GRANT UPDATE(revoked_at) ON identity.api_keys TO hgw_app;
-- Bootstrap is an offline, separate operator connection, never a public API.
CREATE POLICY bootstrap ON identity.tenants TO hgw_identity_bootstrap USING (true) WITH CHECK (true);
CREATE POLICY bootstrap ON identity.projects TO hgw_identity_bootstrap USING (true) WITH CHECK (true);
CREATE POLICY bootstrap ON identity.api_keys TO hgw_identity_bootstrap USING (true) WITH CHECK (true);
CREATE POLICY bootstrap ON identity.mutation_commits TO hgw_identity_bootstrap USING (true) WITH CHECK (true);
GRANT SELECT,INSERT ON identity.tenants,identity.projects,identity.api_keys,identity.mutation_commits TO hgw_identity_bootstrap;

-- Fixed search_path and fully qualified names prevent object substitution.
-- +goose StatementBegin
CREATE FUNCTION identity.lookup_key(p_id uuid)
RETURNS TABLE(id uuid, tenant_id uuid, project_id uuid, verifier bytea, scopes text[],
 created_at timestamptz, expires_at timestamptz, revoked_at timestamptz,
 revocation_epoch bigint, tenant_active boolean, project_active boolean)
LANGUAGE sql STABLE SECURITY DEFINER SET search_path=pg_catalog,pg_temp
AS $$
 SELECT k.id,k.tenant_id,k.project_id,k.verifier,k.scopes,k.created_at,k.expires_at,k.revoked_at,
 t.revocation_epoch,t.active,(k.project_id IS NULL OR COALESCE(p.active,false))
 FROM identity.api_keys k JOIN identity.tenants t ON t.id=k.tenant_id
 LEFT JOIN identity.projects p ON p.tenant_id=k.tenant_id AND p.id=k.project_id
 WHERE k.id=p_id
$$;
-- +goose StatementEnd
ALTER FUNCTION identity.lookup_key(uuid) OWNER TO hgw_identity_lookup;
REVOKE ALL ON FUNCTION identity.lookup_key(uuid) FROM PUBLIC;
GRANT EXECUTE ON FUNCTION identity.lookup_key(uuid) TO hgw_app;

CREATE POLICY epoch_owner ON identity.tenants TO hgw_identity_owner
 USING (id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)
 WITH CHECK (id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);

-- Trigger changes share the tenant row lock used by authorized mutations.
-- +goose StatementBegin
CREATE FUNCTION identity.bump_epoch() RETURNS trigger
LANGUAGE plpgsql SECURITY DEFINER SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF TG_TABLE_NAME='tenants' THEN
  IF OLD.active IS DISTINCT FROM NEW.active THEN NEW.revocation_epoch:=OLD.revocation_epoch+1; END IF;
  RETURN NEW;
 END IF;
 UPDATE identity.tenants SET revocation_epoch=revocation_epoch+1 WHERE id=NEW.tenant_id;
 RETURN NEW;
END $$;
-- +goose StatementEnd
ALTER FUNCTION identity.bump_epoch() OWNER TO hgw_identity_owner;
REVOKE ALL ON FUNCTION identity.bump_epoch() FROM PUBLIC;
CREATE TRIGGER tenant_epoch BEFORE UPDATE OF active ON identity.tenants
 FOR EACH ROW EXECUTE FUNCTION identity.bump_epoch();
CREATE TRIGGER key_epoch AFTER UPDATE OF revoked_at ON identity.api_keys
 FOR EACH ROW WHEN (OLD.revoked_at IS DISTINCT FROM NEW.revoked_at) EXECUTE FUNCTION identity.bump_epoch();
CREATE TRIGGER project_epoch AFTER UPDATE OF active ON identity.projects
 FOR EACH ROW WHEN (OLD.active IS DISTINCT FROM NEW.active) EXECUTE FUNCTION identity.bump_epoch();

-- +goose Down
DROP SCHEMA identity CASCADE;
-- Shared cluster roles are deliberately retained; other databases may use them.
