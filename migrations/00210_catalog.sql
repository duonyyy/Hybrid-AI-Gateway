-- FILE SPECIFICATION — L2 STANDARD
-- Path: migrations/00210_catalog.sql
-- Milestone: M2
-- Owner: M2-T02
--
-- Purpose / responsibilities:
-- Create provider, model, version, endpoint and pricing catalog schema.
--
-- Boundaries / invariants:
-- Preserve historical identities and secret references; no inline secrets.
--
-- Dependency boundary:
-- Approved schema sequence, Goose and role grants; do not require future milestones to migrate active schema.
--
-- Verification expectations:
-- Test constraints, version history and deactivation.
--
-- Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
-- Task prerequisites: M1-T01, M2-T01
-- References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
-- Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.


-- +goose Up
-- Extend exact scopes without silently promoting existing principals.
ALTER TABLE identity.api_keys DROP CONSTRAINT api_keys_scopes_check;
ALTER TABLE identity.api_keys ADD CONSTRAINT api_keys_scopes_check CHECK (
 cardinality(scopes) BETWEEN 1 AND 7 AND array_position(scopes,NULL) IS NULL AND
 scopes <@ ARRAY['identity:read','projects:write','keys:write','tenant:write','inference:invoke','catalog:read','catalog:write']::text[]);
-- +goose StatementBegin
DO $$ BEGIN
 IF NOT EXISTS(SELECT FROM pg_roles WHERE rolname='hgw_catalog_owner') THEN
  CREATE ROLE hgw_catalog_owner NOLOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION;
 END IF;
 IF EXISTS(SELECT FROM pg_roles WHERE rolname='hgw_catalog_owner' AND (rolcanlogin OR rolsuper OR rolbypassrls OR rolcreatedb OR rolcreaterole OR rolreplication))
 OR pg_has_role('hgw_app','hgw_catalog_owner','MEMBER') THEN RAISE EXCEPTION 'unsafe catalog owner role'; END IF;
END $$;
-- +goose StatementEnd
CREATE SCHEMA catalog AUTHORIZATION hgw_catalog_owner;
REVOKE ALL ON SCHEMA catalog FROM PUBLIC;
GRANT USAGE ON SCHEMA catalog TO hgw_app;
-- +goose StatementBegin
CREATE FUNCTION catalog.valid_capabilities(c jsonb) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog,pg_temp AS $$
DECLARE field text;ctx bigint;out_tokens bigint;
BEGIN
 IF jsonb_typeof(c) IS DISTINCT FROM 'object' OR NOT c ?& ARRAY['chat','embeddings','streaming','images','audio','tools','structured__output','sampling','stop','embedding__dimensions','context__tokens','max__output__tokens']
 OR c-ARRAY['chat','embeddings','streaming','images','audio','tools','structured__output','sampling','stop','embedding__dimensions','context__tokens','max__output__tokens']::text[] <> '{}'::jsonb THEN RETURN false;END IF;
 FOREACH field IN ARRAY ARRAY['chat','embeddings','streaming','images','audio','tools','structured__output','sampling','stop','embedding__dimensions'] LOOP
  IF jsonb_typeof(c->field) IS DISTINCT FROM 'boolean' THEN RETURN false;END IF;
 END LOOP;
 IF jsonb_typeof(c->'context__tokens') IS DISTINCT FROM 'number' OR jsonb_typeof(c->'max__output__tokens') IS DISTINCT FROM 'number'
 OR (c->>'context__tokens') !~ '^[0-9]{1,10}$' OR (c->>'max__output__tokens') !~ '^[0-9]{1,10}$' THEN RETURN false;END IF;
 ctx:=(c->>'context__tokens')::bigint;out_tokens:=(c->>'max__output__tokens')::bigint;
 IF ctx<1 OR ctx>1000000000 OR out_tokens<0 OR out_tokens>ctx OR (c->>'chat')::boolean AND out_tokens=0
 OR NOT((c->>'chat')::boolean OR (c->>'embeddings')::boolean) THEN RETURN false;END IF;
 IF NOT(c->>'chat')::boolean AND (c->>'streaming')::boolean OR NOT(c->>'chat')::boolean AND (c->>'images')::boolean
 OR NOT(c->>'chat')::boolean AND (c->>'audio')::boolean OR NOT(c->>'chat')::boolean AND (c->>'tools')::boolean
 OR NOT(c->>'chat')::boolean AND (c->>'structured__output')::boolean OR NOT(c->>'chat')::boolean AND (c->>'sampling')::boolean
 OR NOT(c->>'chat')::boolean AND (c->>'stop')::boolean OR NOT(c->>'embeddings')::boolean AND (c->>'embedding__dimensions')::boolean THEN RETURN false;END IF;
 RETURN true;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION catalog.capability_subset(parent jsonb,child jsonb) RETURNS boolean LANGUAGE plpgsql IMMUTABLE SET search_path=pg_catalog,pg_temp AS $$
DECLARE field text;
BEGIN
 IF NOT catalog.valid_capabilities(parent) OR NOT catalog.valid_capabilities(child) THEN RETURN false;END IF;
 FOREACH field IN ARRAY ARRAY['chat','embeddings','streaming','images','audio','tools','structured__output','sampling','stop','embedding__dimensions'] LOOP
  IF (child->>field)::boolean AND NOT(parent->>field)::boolean THEN RETURN false;END IF;
 END LOOP;
 RETURN (child->>'context__tokens')::bigint<=(parent->>'context__tokens')::bigint
 AND (child->>'max__output__tokens')::bigint<=(parent->>'max__output__tokens')::bigint;
END $$;
-- +goose StatementEnd
CREATE TABLE catalog.providers(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 200),
 kind text NOT NULL CHECK(kind IN ('openai','anthropic','gemini','vllm','sglang','ollama','openai-compatible')),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.providers OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.providers ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.providers FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.providers TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.providers TO hgw_app;
GRANT UPDATE(active,revision) ON catalog.providers TO hgw_app;
CREATE TABLE catalog.credential_refs(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 provider_id uuid NOT NULL,
 reference text NOT NULL CHECK(reference ~ ('^secret://' || tenant_id::text || '/' || provider_id::text || '/[A-Za-z0-9_-]{1,100}$')),
 FOREIGN KEY(tenant_id,provider_id) REFERENCES catalog.providers(tenant_id,id),
 UNIQUE(tenant_id,id,provider_id),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.credential_refs OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.credential_refs ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.credential_refs FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.credential_refs TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.credential_refs TO hgw_app;
GRANT UPDATE(active,revision) ON catalog.credential_refs TO hgw_app;
CREATE TABLE catalog.models(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 provider_id uuid NOT NULL,
 project_id uuid,
 name text NOT NULL CHECK(length(btrim(name)) BETWEEN 1 AND 200),
 capabilities jsonb NOT NULL CHECK(catalog.valid_capabilities(capabilities)),
 visible boolean NOT NULL DEFAULT false,
 FOREIGN KEY(tenant_id,provider_id) REFERENCES catalog.providers(tenant_id,id),
 FOREIGN KEY(tenant_id,project_id) REFERENCES identity.projects(tenant_id,id),
 UNIQUE(tenant_id,id,provider_id),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.models OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.models ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.models FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.models TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.models TO hgw_app;
GRANT UPDATE(active,revision,visible) ON catalog.models TO hgw_app;
CREATE TABLE catalog.model_versions(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 provider_id uuid NOT NULL,
 model_id uuid NOT NULL,
 version text NOT NULL CHECK(version ~ '^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$'),
 upstream_model text NOT NULL CHECK(upstream_model ~ '^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$' AND upstream_model !~ '(^|/)\.\.?(/|$)' AND upstream_model !~ '//'),
 capabilities jsonb NOT NULL CHECK(catalog.valid_capabilities(capabilities)),
 usage_reporting text NOT NULL CHECK(usage_reporting IN ('optional','available','unavailable')),
 FOREIGN KEY(tenant_id,model_id,provider_id) REFERENCES catalog.models(tenant_id,id,provider_id),
 UNIQUE(tenant_id,model_id,version),
 UNIQUE(tenant_id,id,model_id),
 UNIQUE(tenant_id,id,model_id,provider_id),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.model_versions OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.model_versions ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.model_versions FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.model_versions TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.model_versions TO hgw_app;
GRANT UPDATE(active,revision) ON catalog.model_versions TO hgw_app;
CREATE TABLE catalog.endpoints(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 provider_id uuid NOT NULL,
 model_id uuid NOT NULL,
 version_id uuid NOT NULL,
 credential_id uuid,
 base_url text NOT NULL CHECK(length(base_url) BETWEEN 1 AND 2048 AND base_url ~ '^https?://'),
 policy_id text NOT NULL CHECK(policy_id ~ '^[A-Za-z0-9_-]{1,100}$'),
 region text NOT NULL CHECK(region ~ '^[A-Za-z0-9_-]{1,100}$'),
 capacity_domain text NOT NULL CHECK(capacity_domain ~ '^[A-Za-z0-9_-]{1,100}$'),
 capabilities jsonb NOT NULL CHECK(catalog.valid_capabilities(capabilities)),
 usage_reporting text NOT NULL CHECK(usage_reporting IN ('optional','available','unavailable')),
 FOREIGN KEY(tenant_id,version_id,model_id,provider_id) REFERENCES catalog.model_versions(tenant_id,id,model_id,provider_id),
 FOREIGN KEY(tenant_id,credential_id,provider_id) REFERENCES catalog.credential_refs(tenant_id,id,provider_id),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.endpoints OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.endpoints ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.endpoints FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.endpoints TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.endpoints TO hgw_app;
GRANT UPDATE(active,revision) ON catalog.endpoints TO hgw_app;
CREATE TABLE catalog.pricing(
 tenant_id uuid NOT NULL REFERENCES identity.tenants(id),
 id uuid NOT NULL CHECK(id<>'00000000-0000-0000-0000-000000000000'),
 model_id uuid NOT NULL,
 version_id uuid NOT NULL,
 version bigint NOT NULL CHECK(version>0),
 currency text NOT NULL CHECK(currency IN ('USD','VND','EUR','GBP','JPY','CNY','AUD','CAD','SGD','KRW')),
 unit_tokens bigint NOT NULL CHECK(unit_tokens BETWEEN 1 AND 1000000000000),
 input_micros bigint NOT NULL CHECK(input_micros>=0),
 output_micros bigint NOT NULL CHECK(output_micros>=0),
 cache_micros bigint NOT NULL CHECK(cache_micros>=0),
 reasoning_micros bigint NOT NULL CHECK(reasoning_micros>=0),
 effective_from timestamptz NOT NULL,
 FOREIGN KEY(tenant_id,version_id,model_id) REFERENCES catalog.model_versions(tenant_id,id,model_id),
 UNIQUE(tenant_id,version_id,version),
 UNIQUE(tenant_id,version_id,currency,effective_from),
 active boolean NOT NULL DEFAULT true,
 revision bigint NOT NULL DEFAULT 1 CHECK(revision>0),
 created_at timestamptz NOT NULL DEFAULT clock_timestamp(),
 PRIMARY KEY(tenant_id,id)
);
ALTER TABLE catalog.pricing OWNER TO hgw_catalog_owner;
ALTER TABLE catalog.pricing ENABLE ROW LEVEL SECURITY;
ALTER TABLE catalog.pricing FORCE ROW LEVEL SECURITY;
CREATE POLICY tenant_scope ON catalog.pricing TO hgw_app USING(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid) WITH CHECK(tenant_id=NULLIF(current_setting('app.tenant_id',true),'')::uuid);
GRANT SELECT,INSERT ON catalog.pricing TO hgw_app;
GRANT UPDATE(active,revision) ON catalog.pricing TO hgw_app;
CREATE INDEX models_project ON catalog.models(tenant_id,project_id,id);
CREATE INDEX endpoints_version ON catalog.endpoints(tenant_id,version_id,id);
CREATE INDEX pricing_effective ON catalog.pricing(tenant_id,version_id,currency,effective_from DESC);
-- +goose StatementBegin
CREATE FUNCTION catalog.preserve_identity() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE allowed text[]:=ARRAY['active','revision'];
BEGIN
 IF TG_TABLE_NAME='models' THEN allowed:=array_append(allowed,'visible');END IF;
 IF to_jsonb(NEW)-allowed IS DISTINCT FROM to_jsonb(OLD)-allowed THEN RAISE EXCEPTION 'immutable catalog identity' USING ERRCODE='23514';END IF;
 NEW.revision:=OLD.revision+1;
 RETURN NEW;
END $$;
-- +goose StatementEnd
-- +goose StatementBegin
CREATE FUNCTION catalog.check_compatibility() RETURNS trigger LANGUAGE plpgsql SET search_path=pg_catalog,pg_temp AS $$
DECLARE parent jsonb;kind text;parent_usage text;
BEGIN
 IF TG_TABLE_NAME='model_versions' THEN
  SELECT capabilities INTO parent FROM catalog.models WHERE tenant_id=NEW.tenant_id AND id=NEW.model_id;
 ELSE
  SELECT capabilities,usage_reporting INTO parent,parent_usage FROM catalog.model_versions WHERE tenant_id=NEW.tenant_id AND id=NEW.version_id;
 END IF;
 IF parent IS NULL OR NOT catalog.capability_subset(parent,NEW.capabilities) THEN RAISE EXCEPTION 'incompatible catalog capabilities' USING ERRCODE='23514';END IF;
 SELECT p.kind INTO kind FROM catalog.providers p WHERE p.tenant_id=NEW.tenant_id AND p.id=NEW.provider_id;
 IF kind='anthropic' AND ((NEW.capabilities->>'embeddings')::boolean OR (NEW.capabilities->>'audio')::boolean)
 OR kind<>'gemini' AND (NEW.capabilities->>'audio')::boolean THEN RAISE EXCEPTION 'unsupported adapter capability' USING ERRCODE='23514';END IF;
 IF TG_TABLE_NAME='endpoints' THEN
  IF kind IN ('openai','anthropic','gemini') AND NEW.credential_id IS NULL THEN RAISE EXCEPTION 'cloud credential reference required' USING ERRCODE='23514';END IF;
  IF parent_usage='unavailable' AND NEW.usage_reporting<>'unavailable' THEN RAISE EXCEPTION 'incompatible usage reporting' USING ERRCODE='23514';END IF;
 END IF;
 RETURN NEW;
END $$;
-- +goose StatementEnd
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.providers FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.credential_refs FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.models FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.model_versions FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.endpoints FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER preserve_identity BEFORE UPDATE ON catalog.pricing FOR EACH ROW EXECUTE FUNCTION catalog.preserve_identity();
CREATE TRIGGER compatibility BEFORE INSERT ON catalog.model_versions FOR EACH ROW EXECUTE FUNCTION catalog.check_compatibility();
CREATE TRIGGER compatibility BEFORE INSERT ON catalog.endpoints FOR EACH ROW EXECUTE FUNCTION catalog.check_compatibility();
ALTER FUNCTION catalog.valid_capabilities(jsonb) OWNER TO hgw_catalog_owner;
REVOKE ALL ON FUNCTION catalog.valid_capabilities(jsonb) FROM PUBLIC;
ALTER FUNCTION catalog.capability_subset(jsonb,jsonb) OWNER TO hgw_catalog_owner;
REVOKE ALL ON FUNCTION catalog.capability_subset(jsonb,jsonb) FROM PUBLIC;
ALTER FUNCTION catalog.preserve_identity() OWNER TO hgw_catalog_owner;
REVOKE ALL ON FUNCTION catalog.preserve_identity() FROM PUBLIC;
ALTER FUNCTION catalog.check_compatibility() OWNER TO hgw_catalog_owner;
REVOKE ALL ON FUNCTION catalog.check_compatibility() FROM PUBLIC;
GRANT EXECUTE ON FUNCTION catalog.valid_capabilities(jsonb) TO hgw_app;
GRANT EXECUTE ON FUNCTION catalog.capability_subset(jsonb,jsonb) TO hgw_app;

-- +goose Down
DROP SCHEMA catalog CASCADE;
ALTER TABLE identity.api_keys DROP CONSTRAINT api_keys_scopes_check;
-- Downgrade fails atomically if catalog scopes still exist; never silently strip
-- authorization. The offline operator must explicitly resolve those grants.
ALTER TABLE identity.api_keys ADD CONSTRAINT api_keys_scopes_check CHECK(
 cardinality(scopes) BETWEEN 1 AND 5 AND array_position(scopes,NULL) IS NULL AND
 scopes <@ ARRAY['identity:read','projects:write','keys:write','tenant:write','inference:invoke']::text[]);
