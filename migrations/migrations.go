// Package migrations embeds the implemented M0-M2 migrations for Goose.
package migrations

import "embed"

//go:embed 00001_foundation.sql 00002_app_schema_usage.sql 00200_identity.sql 00210_catalog.sql 00220_routing_audit.sql
var Files embed.FS
