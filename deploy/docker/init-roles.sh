#!/usr/bin/env bash
set -euo pipefail

# Idempotently provisions restricted development login roles without superuser or BYPASSRLS.
# Never resets or drops existing databases or roles silently.

psql_bin="${PSQL:-psql}"
admin_dsn="${GATEWAY_ADMIN_DATABASE_URL:?GATEWAY_ADMIN_DATABASE_URL is required}"
app_pass="${GATEWAY_APP_PASSWORD:?GATEWAY_APP_PASSWORD is required}"
bootstrap_pass="${GATEWAY_BOOTSTRAP_PASSWORD:?GATEWAY_BOOTSTRAP_PASSWORD is required}"

"$psql_bin" "$admin_dsn" -v ON_ERROR_STOP=1 \
  -v app_pass="$app_pass" \
  -v bootstrap_pass="$bootstrap_pass" <<'SQL'
DO $$
BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'gateway_app') THEN
    CREATE ROLE gateway_app LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION;
  END IF;
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = 'gateway_bootstrap') THEN
    CREATE ROLE gateway_bootstrap LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION;
  END IF;
  IF EXISTS (
    SELECT FROM pg_roles
    WHERE rolname IN ('gateway_app', 'gateway_bootstrap')
      AND (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication)
  ) THEN
    RAISE EXCEPTION 'existing login role has prohibited elevated privileges';
  END IF;
END $$;

ALTER ROLE gateway_app WITH PASSWORD :'app_pass';
ALTER ROLE gateway_bootstrap WITH PASSWORD :'bootstrap_pass';

DO $$
BEGIN
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'hgw_app') THEN
    GRANT hgw_app TO gateway_app;
  END IF;
  IF EXISTS (SELECT FROM pg_roles WHERE rolname = 'hgw_identity_bootstrap') THEN
    GRANT hgw_identity_bootstrap TO gateway_bootstrap;
  END IF;
END $$;
SQL
