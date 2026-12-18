// Package app composes disabled public inference or explicitly isolated fixtures.
package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"hybrid-ai-gateway/internal/config"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/tenant"
)

func Run(ctx context.Context, c config.Config, logger *slog.Logger) error {
	service := inference.NewService()
	closeFixture := func() {}
	if c.Mode == "fixture" {
		var err error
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
		identityPool, auth, adminHandler, err = identityRuntime(ctx, c.IdentityDatabaseURL, c.IdentityLocalAdmin, c.CatalogPolicyFile, logger)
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
	publicListener, err := net.Listen("tcp", c.PublicAddress)
	if err != nil {
		return fmt.Errorf("bind public listener: %w", err)
	}
	defer publicListener.Close()
	managementListener, err := net.Listen("tcp", c.ManagementAddress)
	if err != nil {
		return fmt.Errorf("bind management listener: %w", err)
	}
	defer managementListener.Close()
	var requests atomic.Uint64
	public := httpserver.New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		publicHandler.ServeHTTP(w, r)
	}))
	managementMux := http.NewServeMux()
	health := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"status": "ready", "mode": c.Mode, "production_dispatch": false})
	}
	managementMux.HandleFunc("GET /healthz", health)
	managementMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if identityPool != nil {
			checkCtx, cancel := context.WithTimeout(r.Context(), time.Second)
			defer cancel()
			if identityPool.Ping(checkCtx) != nil {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("{\"status\":\"not_ready\"}"))
				return
			}
		}
		health(w, r)
	})
	if adminHandler != nil {
		managementMux.Handle("/admin/", adminHandler)
	}
	managementMux.HandleFunc("GET /metrics", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		_, _ = fmt.Fprintf(w, "# TYPE gateway_http_requests_total counter\ngateway_http_requests_total %d\n# TYPE gateway_production_dispatch_enabled gauge\ngateway_production_dispatch_enabled 0\n", requests.Load())
	})
	management := httpserver.New(managementMux)
	management.WriteTimeout = 5 * time.Second
	failures := make(chan error, 2)
	serve := func(server *http.Server, listener net.Listener) {
		err := server.Serve(listener)
		if errors.Is(err, http.ErrServerClosed) {
			err = nil
		}
		failures <- err
	}
	go serve(public, publicListener)
	go serve(management, managementListener)
	logger.Info("gateway started", "mode", c.Mode, "public", c.PublicAddress, "management", c.ManagementAddress, "production_dispatch", false)
	var result error
	select {
	case <-ctx.Done():
	case result = <-failures:
	}
	shutdownContext, cancel := context.WithTimeout(context.Background(), c.ShutdownTimeout)
	defer cancel()
	// Stop accepting requests before draining existing streams.
	public.SetKeepAlivesEnabled(false)
	if err := public.Shutdown(shutdownContext); err != nil {
		_ = public.Close()
		if result == nil {
			result = err
		}
	}
	if err := management.Shutdown(shutdownContext); err != nil {
		_ = management.Close()
		if result == nil {
			result = err
		}
	}
	return result
}
