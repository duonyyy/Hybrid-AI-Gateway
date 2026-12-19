-- +goose Up
-- +goose StatementBegin
DO $$
BEGIN
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_app') THEN
  CREATE ROLE hgw_app NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname='hgw_meta_owner') THEN
  CREATE ROLE hgw_meta_owner NOLOGIN NOSUPERUSER NOCREATEDB NOCREATEROLE NOREPLICATION NOBYPASSRLS;
 END IF;
 IF EXISTS (SELECT FROM pg_roles WHERE rolname IN ('hgw_app','hgw_meta_owner')
            AND (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolcanlogin OR rolreplication)) THEN
  RAISE EXCEPTION 'unsafe existing foundation role';
 END IF;
 IF pg_has_role('hgw_app','hgw_meta_owner','MEMBER') THEN
  RAISE EXCEPTION 'unsafe foundation role membership';
 END IF;
END $$;
-- +goose StatementEnd

CREATE SCHEMA IF NOT EXISTS gateway_meta AUTHORIZATION hgw_meta_owner;
REVOKE ALL ON SCHEMA gateway_meta FROM PUBLIC;

CREATE TABLE IF NOT EXISTS gateway_meta.foundation_info (
 id smallint PRIMARY KEY CHECK (id = 1),
 initialized_at timestamptz NOT NULL DEFAULT clock_timestamp()
);
ALTER TABLE gateway_meta.foundation_info OWNER TO hgw_meta_owner;
REVOKE ALL ON TABLE gateway_meta.foundation_info FROM PUBLIC;
INSERT INTO gateway_meta.foundation_info (id) VALUES (1) ON CONFLICT (id) DO NOTHING;

-- +goose Down
DROP SCHEMA IF EXISTS gateway_meta CASCADE;
-- Shared cluster roles are retained safely across databases.
