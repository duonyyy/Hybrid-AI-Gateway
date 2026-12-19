// Package app composes disabled public inference or explicitly isolated fixtures.
package app

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/config"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/platform/cache"
	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/platform/lifecycle"
	"hybrid-ai-gateway/internal/platform/observability"
	"hybrid-ai-gateway/internal/tenant"
)

func Run(ctx context.Context, c config.Config, logger *slog.Logger) error {
	tel, err := observability.New(observability.Options{
		ServiceName: "hybrid-ai-gateway",
		Logger:      logger,
	})
	if err != nil {
		return err
	}
	defer func() {
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tel.Shutdown(shutdownCtx)
	}()

	service := inference.NewService()
	closeFixture := func() {}
	if c.Mode == "fixture" {
		service, closeFixture, err = startFixture()
		if err != nil {
			return err
		}
	}
	defer closeFixture()

	handler, err := inference.NewHandler(service, inference.DefaultHTTPOptions())
	if err != nil {
		return err
	}
	var publicHandler http.Handler = handler
	var identityPool *pgxpool.Pool
	var adminHandler http.Handler
	if c.IdentityDatabaseURL != "" {
		var auth *identity.Authenticator
		identityPool, auth, adminHandler, err = identityRuntime(ctx, c.IdentityDatabaseURL, c.IdentityLocalAdmin, c.CatalogPolicyFile, tel.Logger)
		if err != nil {
			return err
		}
		defer identityPool.Close()
		securedInference := auth.Middleware(identity.RequireScope(tenant.ScopeInference, handler))
		publicHandler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/v1/models" {
				adminHandler.ServeHTTP(w, r)
				return
			}
			securedInference.ServeHTTP(w, r)
		})
	}

	var cacheClient *cache.Client
	if c.CacheURL != "" {
		cacheClient, err = cache.Open(ctx, c.CacheURL)
		if err != nil {
			return err
		}
		defer func() { _ = cacheClient.Close() }()
	}

	state := &lifecycle.State{}
	managementMux := http.NewServeMux()
	health := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ready", "mode": c.Mode, "production_dispatch": false})
	}
	managementMux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "alive", "mode": c.Mode, "production_dispatch": false})
	})
	managementMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if state.Draining() {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"status":"draining"}`))
			return
		}
		if identityPool != nil {
			checkCtx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if identityPool.Ping(checkCtx) != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"not_ready"}`))
				return
			}
		}
		if cacheClient != nil {
			checkCtx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if cacheClient.Ping(checkCtx) != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"status":"not_ready"}`))
				return
			}
		}
		health(w, r)
	})
	if adminHandler != nil {
		managementMux.Handle("/admin/", adminHandler)
	}
	managementMux.Handle("GET /metrics", tel.MetricsHandler())

	securedPublic := tel.Middleware(httpserver.Middleware(publicHandler, c.MaxBodyBytes))
	return lifecycle.Serve(ctx, lifecycle.Options{
		PublicAddress:     c.PublicAddress,
		ManagementAddress: c.ManagementAddress,
		PublicHandler:     securedPublic,
		ManagementHandler: httpserver.Middleware(managementMux, c.MaxBodyBytes),
		ShutdownTimeout:   c.ShutdownTimeout,
		Logger:            tel.Logger,
		State:             state,
	})
}
