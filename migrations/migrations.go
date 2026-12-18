// Package migrations embeds only implemented identity migrations for Goose.
package migrations

import "embed"

//go:embed 00200_identity.sql 00210_catalog.sql 00220_routing_audit.sql
var Files embed.FS
