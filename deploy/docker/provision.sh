#!/usr/bin/env bash
set -euo pipefail
# libpq requires 0600; never chmod the mounted secret itself.
cp /run/secrets/operator_pgpass /tmp/operator_pgpass
chmod 600 /tmp/operator_pgpass
export PGPASSFILE=/tmp/operator_pgpass
export GATEWAY_ADMIN_DATABASE_URL='postgres://postgres@postgres:5432/gateway?sslmode=disable'
export GATEWAY_APP_PASSWORD="$(cat /run/secrets/app_password)"
export GATEWAY_BOOTSTRAP_PASSWORD="$(cat /run/secrets/bootstrap_password)"
exec bash /opt/init-roles.sh
