
-- +goose Up
ALTER TABLE identity.api_keys DROP CONSTRAINT api_keys_scopes_check;
ALTER TABLE identity.api_keys ADD CONSTRAINT api_keys_scopes_check CHECK(cardinality(scopes) BETWEEN 1 AND 10 AND array_position(scopes,NULL) IS NULL AND scopes <@ ARRAY['identity:read','projects:write','keys:write','tenant:write','inference:invoke','catalog:read','catalog:write','policy:read','policy:write','audit:read']::text[]);
-- +goose StatementBegin
DO $$ BEGIN
 IF NOT EXISTS(SELECT FROM pg_roles WHERE rolname='hgw_governance_owner') THEN
 CREATE ROLE hgw_governance_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;END IF;
 IF EXISTS(SELECT FROM pg_roles WHERE rolname='hgw_governance_owner' AND(rolcanlogin OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication)) OR pg_has_role('hgw_app','hgw_governance_owner','MEMBER') THEN RAISE EXCEPTION 'unsafe governance owner';END IF;
END $$;
-- +goose StatementEnd
CREATE SCHEMA routing AUTHORIZATION hgw_governance_owner;
CREATE SCHEMA audit AUTHORIZATION hgw_governance_owner;
REVOKE ALL ON SCHEMA routing,audit FROM PUBLIC;
GRANT USAGE ON SCHEMA routing,audit TO hgw_app;
CREATE TABLE routing.policies(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),id uuid NOT NULL,project_id uuid,name text NOT NULL CHECK(length(name) BETWEEN 1 AND 100),
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),revocation_epoch bigint NOT NULL DEFAULT 0 CHECK(revocation_epoch>=0),active_version_id uuid,published_at timestamptz,
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),PRIMARY KEY(tenant_id,id),FOREIGN KEY(tenant_id,project_id) REFERENCES identity.projects(tenant_id,id),
 CHECK((active_version_id IS NULL)=(published_at IS NULL)));
CREATE TABLE routing.policy_versions(
 tenant_id uuid NOT NULL,policy_id uuid NOT NULL,id uuid NOT NULL,ordinal bigint NOT NULL CHECK(ordinal>0),spec jsonb NOT NULL CHECK(jsonb_typeof(spec)='object' AND octet_length(spec::text)<=65536),
 digest bytea NOT NULL CHECK(octet_length(digest)=32),created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id),UNIQUE(tenant_id,policy_id,id),UNIQUE(tenant_id,policy_id,ordinal),FOREIGN KEY(tenant_id,policy_id) REFERENCES routing.policies(tenant_id,id));
ALTER TABLE routing.policies ADD FOREIGN KEY(tenant_id,id,active_version_id) REFERENCES routing.policy_versions(tenant_id,policy_id,id);
ALTER TABLE catalog.endpoints ADD CONSTRAINT policy_endpoint_identity UNIQUE(tenant_id,id,version_id,model_id,provider_id);
ALTER TABLE catalog.pricing ADD CONSTRAINT policy_pricing_identity UNIQUE(tenant_id,id,version_id,model_id);
CREATE TABLE routing.policy_targets(
 tenant_id uuid NOT NULL,policy_id uuid NOT NULL,version_id uuid NOT NULL,endpoint_id uuid NOT NULL,provider_id uuid NOT NULL,model_id uuid NOT NULL,model_version_id uuid NOT NULL,pricing_id uuid NOT NULL,
 PRIMARY KEY(tenant_id,version_id,endpoint_id),FOREIGN KEY(tenant_id,policy_id,version_id) REFERENCES routing.policy_versions(tenant_id,policy_id,id),
 FOREIGN KEY(tenant_id,endpoint_id,model_version_id,model_id,provider_id) REFERENCES catalog.endpoints(tenant_id,id,version_id,model_id,provider_id),
 FOREIGN KEY(tenant_id,model_version_id,model_id,provider_id) REFERENCES catalog.model_versions(tenant_id,id,model_id,provider_id),
 FOREIGN KEY(tenant_id,pricing_id,model_version_id,model_id) REFERENCES catalog.pricing(tenant_id,id,version_id,model_id));
CREATE TABLE routing.aliases(
 tenant_id uuid NOT NULL,name text NOT NULL CHECK(name ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$'),policy_id uuid NOT NULL,version_id uuid NOT NULL,
 PRIMARY KEY(tenant_id,name),FOREIGN KEY(tenant_id,policy_id,version_id) REFERENCES routing.policy_versions(tenant_id,policy_id,id));
CREATE TABLE audit.events(
 tenant_id uuid NOT NULL,operation_id uuid NOT NULL,actor_key_id uuid NOT NULL,project_id uuid,
 action text NOT NULL CHECK(action ~ '^[a-z][a-z._]{1,79}$'),resource_id uuid NOT NULL,
 previous_version text NOT NULL CHECK(previous_version ~ '^([0-9]{1,19}|[0-9a-f-]{36})?$'),new_version text NOT NULL CHECK(new_version ~ '^([0-9]{1,19}|[0-9a-f-]{36})?$'),
 correlation_id uuid NOT NULL,occurred_at timestamptz NOT NULL DEFAULT clock_timestamp(),outcome text NOT NULL DEFAULT 'committed' CHECK(outcome='committed'),
 transaction_id bigint NOT NULL DEFAULT txid_current(),PRIMARY KEY(tenant_id,operation_id),
 FOREIGN KEY(tenant_id,actor_key_id) REFERENCES identity.api_keys(tenant_id,id),FOREIGN KEY(tenant_id,project_id) REFERENCES identity.projects(tenant_id,id));
CREATE INDEX audit_resource ON audit.events(tenant_id,resource_id,occurred_at DESC);
CREATE INDEX aliases_policy ON routing.aliases(tenant_id,policy_id);
-- +goose StatementBegin
CREATE FUNCTION routing.immutable_record() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN RAISE EXCEPTION 'immutable historical record' USING ERRCODE='23514';END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION routing.policy_update() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF to_jsonb(NEW)-ARRAY['revision','revocation_epoch','active_version_id','published_at'] IS DISTINCT FROM to_jsonb(OLD)-ARRAY['revision','revocation_epoch','active_version_id','published_at'] OR NEW.revision<>OLD.revision+1 OR NEW.revocation_epoch<OLD.revocation_epoch THEN RAISE EXCEPTION 'invalid policy revision' USING ERRCODE='23514';END IF; RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION routing.require_audit() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
BEGIN
 IF NOT EXISTS(SELECT FROM audit.events e WHERE e.tenant_id=NEW.tenant_id AND e.resource_id=NEW.id AND e.action IN('policy.create','policy.version.create','policy.publish','policy.revoke') AND e.transaction_id=txid_current()) THEN RAISE EXCEPTION 'mandatory policy audit missing' USING ERRCODE='23514';END IF;RETURN NULL;
END $$;
-- +goose StatementEnd
CREATE TRIGGER immutable BEFORE UPDATE OR DELETE ON routing.policy_versions FOR EACH ROW EXECUTE FUNCTION routing.immutable_record();
CREATE TRIGGER immutable BEFORE UPDATE OR DELETE ON routing.policy_targets FOR EACH ROW EXECUTE FUNCTION routing.immutable_record();
CREATE TRIGGER immutable BEFORE UPDATE OR DELETE ON audit.events FOR EACH ROW EXECUTE FUNCTION routing.immutable_record();
CREATE TRIGGER policy_update BEFORE UPDATE ON routing.policies FOR EACH ROW EXECUTE FUNCTION routing.policy_update();
CREATE CONSTRAINT TRIGGER mandatory_audit AFTER INSERT OR UPDATE ON routing.policies DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION routing.require_audit();
-- +goose StatementBegin
DO $$ DECLARE s text;t text;BEGIN
 FOREACH s IN ARRAY ARRAY['routing','audit'] LOOP
  FOR t IN SELECT tablename FROM pg_tables WHERE schemaname=s LOOP
   EXECUTE format('ALTER TABLE %I.%I OWNER TO hgw_governance_owner',s,t);
   EXECUTE format('ALTER TABLE %I.%I ENABLE ROW LEVEL SECURITY',s,t);
   EXECUTE format('ALTER TABLE %I.%I FORCE ROW LEVEL SECURITY',s,t);
   EXECUTE format($policy$CREATE POLICY tenant_scope ON %I.%I USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid)$policy$,s,t);
   EXECUTE format('GRANT SELECT ON %I.%I TO hgw_app',s,t);
  END LOOP;
 END LOOP;
END $$;
-- +goose StatementEnd
GRANT INSERT ON routing.policies,routing.policy_versions,routing.policy_targets,routing.aliases TO hgw_app;
GRANT UPDATE(revision,revocation_epoch,active_version_id,published_at) ON routing.policies TO hgw_app;
GRANT DELETE ON routing.aliases TO hgw_app;
GRANT INSERT(tenant_id,operation_id,actor_key_id,project_id,action,resource_id,previous_version,new_version,correlation_id) ON audit.events TO hgw_app;
ALTER FUNCTION routing.immutable_record() OWNER TO hgw_governance_owner;
ALTER FUNCTION routing.policy_update() OWNER TO hgw_governance_owner;
ALTER FUNCTION routing.require_audit() OWNER TO hgw_governance_owner;
REVOKE ALL ON FUNCTION routing.immutable_record(),routing.policy_update(),routing.require_audit() FROM PUBLIC;
-- +goose Down
ALTER TABLE routing.policies DROP CONSTRAINT policies_tenant_id_id_active_version_id_fkey;
DROP SCHEMA routing CASCADE;
DROP SCHEMA audit CASCADE;
ALTER TABLE catalog.endpoints DROP CONSTRAINT policy_endpoint_identity;
ALTER TABLE catalog.pricing DROP CONSTRAINT policy_pricing_identity;
ALTER TABLE identity.api_keys DROP CONSTRAINT api_keys_scopes_check;
ALTER TABLE identity.api_keys ADD CONSTRAINT api_keys_scopes_check CHECK(cardinality(scopes) BETWEEN 1 AND 7 AND array_position(scopes,NULL) IS NULL AND scopes <@ ARRAY['identity:read','projects:write','keys:write','tenant:write','inference:invoke','catalog:read','catalog:write']::text[]);
