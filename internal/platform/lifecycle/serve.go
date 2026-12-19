// Package lifecycle coordinates HTTP listeners, readiness draining, and bounded graceful shutdown.
package lifecycle

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"sync/atomic"
	"time"

	"hybrid-ai-gateway/internal/platform/httpserver"
)

// State tracks runtime readiness transitions across startup and shutdown draining.
type State struct {
	draining atomic.Bool
}

func (s *State) SetDraining()   { s.draining.Store(true) }
func (s *State) Draining() bool { return s.draining.Load() }

// Options configures dual-listener HTTP serving and bounded shutdown.
type Options struct {
	PublicAddress     string
	ManagementAddress string
	PublicHandler     http.Handler
	ManagementHandler http.Handler
	ShutdownTimeout   time.Duration
	Logger            *slog.Logger
	State             *State
	// Optional hook invoked once both listeners are bound.
	OnReady func(publicAddr, managementAddr string)
}

// Serve binds both listeners, serves HTTP traffic, and performs bounded shutdown on context cancellation.
func Serve(ctx context.Context, opts Options) error {
	if opts.PublicHandler == nil || opts.ManagementHandler == nil {
		return errors.New("public and management handlers are required")
	}
	if opts.ShutdownTimeout <= 0 {
		opts.ShutdownTimeout = 10 * time.Second
	}
	publicListener, err := net.Listen("tcp", opts.PublicAddress)
	if err != nil {
		return fmt.Errorf("bind public listener: %w", err)
	}
	managementListener, err := net.Listen("tcp", opts.ManagementAddress)
	if err != nil {
		_ = publicListener.Close()
		return fmt.Errorf("bind management listener: %w", err)
	}

	public := httpserver.New(opts.PublicHandler)
	management := httpserver.New(opts.ManagementHandler)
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

	if opts.OnReady != nil {
		opts.OnReady(publicListener.Addr().String(), managementListener.Addr().String())
	}
	if opts.Logger != nil {
		opts.Logger.Info("gateway started", "public", publicListener.Addr().String(), "management", managementListener.Addr().String(), "production_dispatch", false)
	}

	var result error
	select {
	case <-ctx.Done():
	case result = <-failures:
	}

	if opts.State != nil {
		opts.State.SetDraining()
	}

	shutdownContext, cancel := context.WithTimeout(context.Background(), opts.ShutdownTimeout)
	defer cancel()
	// Stop accepting keep-alive requests before draining active streams.
	public.SetKeepAlivesEnabled(false)
	management.SetKeepAlivesEnabled(false)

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
