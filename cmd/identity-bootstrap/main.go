// identity-bootstrap provisions a tenant using an offline, restricted operator.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/tenant"
	"os"
	"time"
)

func main() {
	if err := run(); err != nil {
		var unknown *tenant.UnknownOutcome
		if errors.As(err, &unknown) {
			fmt.Fprintf(os.Stderr, "bootstrap outcome unknown; inspect tenant %s and key %s before retry\n", unknown.TenantID, unknown.ResourceID)
		} else {
			fmt.Fprintln(os.Stderr, "tenant bootstrap failed; no credential disclosed")
		}
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) != 2 {
		return fmt.Errorf("tenant name required")
	}
	dsn := os.Getenv("GATEWAY_BOOTSTRAP_DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("bootstrap DSN required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return err
	}
	config.MaxConns = 2
	config.ConnConfig.RuntimeParams["timezone"] = "UTC"
	config.ConnConfig.ConnectTimeout = 3 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return err
	}
	defer pool.Close()
	t, k, secret, err := identity.Provision(ctx, pool, os.Args[1])
	if err != nil {
		return err
	}
	// This is an explicit, single issuance response to the operator, not a log.
	return json.NewEncoder(os.Stdout).Encode(struct {
		TenantID string `json:"tenant_id"`
		KeyID    string `json:"key_id"`
		Secret   string `json:"secret"`
	}{t.ID, k.ID, secret.Reveal()})
}
