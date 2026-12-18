package app

import (
	"context"
	"hybrid-ai-gateway/internal/catalog"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/audit"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/governance"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/internal/tenant"
)

func identityRuntime(ctx context.Context, dsn string, localAdmin bool, catalogPolicyFile string, logger *slog.Logger) (*pgxpool.Pool, *identity.Authenticator, http.Handler, error) {
	pool, err := persistence.Open(ctx, dsn)
	if err != nil {
		return nil, nil, nil, err
	}
	tenants, err := tenant.NewStore(pool, audit.Store{})
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	keys, err := identity.NewStore(pool, tenants)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	auth, err := identity.NewAuthenticator(keys)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	th, err := tenant.NewHandler(tenants)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	kh, err := identity.NewHandler(keys)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	if err = catalog.CheckDatabase(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	security, err := catalog.ReadSecurityConfig(strings.NewReader(`{"rules":[],"egress_cidrs":[]}`))
	if catalogPolicyFile != "" {
		var file *os.File
		file, err = os.Open(catalogPolicyFile)
		if err == nil {
			security, err = catalog.ReadSecurityConfig(file)
			if closeErr := file.Close(); err == nil {
				err = closeErr
			}
		}
	}
	if err != nil {
		pool.Close()
		return nil, nil, nil, catalog.ErrEndpointDenied
	}
	registry, err := catalog.NewStore(tenants, security)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	catalogHandler, err := catalog.NewHandler(registry)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	if err = governance.CheckDatabase(ctx, pool); err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	cache, err := configuration.NewMemory(1024)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	policies, err := governance.NewStore(tenants, registry, cache, nil)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	policyHandler, err := governance.NewHandler(policies)
	if err != nil {
		pool.Close()
		return nil, nil, nil, err
	}
	mux := http.NewServeMux()
	th.Register(mux)
	kh.Register(mux)
	catalogHandler.Register(mux)
	policyHandler.Register(mux)
	audit.Register(mux, tenants)
	return pool, auth, audit.Correlate(auth.Middleware(mux)), nil
}
