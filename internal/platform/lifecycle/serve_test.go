package lifecycle

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeBindCollisionCleansUpPublicListener(t *testing.T) {
	occupied, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer occupied.Close()

	// Find a free public address to verify it is released on management bind failure.
	probe, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	pubAddr := probe.Addr().String()
	_ = probe.Close()

	err = Serve(context.Background(), Options{
		PublicAddress:     pubAddr,
		ManagementAddress: occupied.Addr().String(),
		PublicHandler:     http.NewServeMux(),
		ManagementHandler: http.NewServeMux(),
		ShutdownTimeout:   time.Second,
	})
	if err == nil {
		t.Fatalf("expected bind collision error")
	}

	// Public address must have been closed cleanly.
	rebind, err := net.Listen("tcp", pubAddr)
	if err != nil {
		t.Fatalf("public listener leaked after management bind failure: %v", err)
	}
	_ = rebind.Close()
}

func TestServeDrainsInFlightAndFlipsReadiness(t *testing.T) {
	state := &State{}
	inFlightStarted := make(chan struct{})
	releaseInFlight := make(chan struct{})
	readyCh := make(chan string, 1)

	pubMux := http.NewServeMux()
	pubMux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		close(inFlightStarted)
		<-releaseInFlight
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("drained"))
	})
	mgmtMux := http.NewServeMux()
	mgmtMux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if state.Draining() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- Serve(ctx, Options{
			PublicAddress:     "127.0.0.1:0",
			ManagementAddress: "127.0.0.1:0",
			PublicHandler:     pubMux,
			ManagementHandler: mgmtMux,
			ShutdownTimeout:   2 * time.Second,
			State:             state,
			OnReady: func(pubAddr, _ string) {
				readyCh <- pubAddr
			},
		})
	}()

	pubAddr := <-readyCh
	respErr := make(chan error, 1)
	respCode := make(chan int, 1)
	go func() {
		resp, err := http.Get("http://" + pubAddr + "/slow")
		if err != nil {
			respErr <- err
			return
		}
		_ = resp.Body.Close()
		respCode <- resp.StatusCode
	}()

	<-inFlightStarted
	cancel()

	// Readiness state must flip to draining before releasing in-flight work.
	deadline := time.Now().Add(time.Second)
	for !state.Draining() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !state.Draining() {
		close(releaseInFlight)
		t.Fatalf("expected state to enter draining during shutdown")
	}

	close(releaseInFlight)
	select {
	case err := <-respErr:
		t.Fatalf("in-flight request failed during graceful drain: %v", err)
	case code := <-respCode:
		if code != http.StatusOK {
			t.Fatalf("expected 200 OK from drained request, got %d", code)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for drained response")
	}

	if err := <-serveDone; err != nil {
		t.Fatalf("Serve returned unexpected error: %v", err)
	}
}

func TestServeForcesCloseOnShutdownTimeout(t *testing.T) {
	started := make(chan struct{})
	unblock := make(chan struct{})
	defer close(unblock)
	readyCh := make(chan string, 1)

	pubMux := http.NewServeMux()
	pubMux.HandleFunc("GET /stuck", func(w http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-unblock:
		case <-r.Context().Done():
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- Serve(ctx, Options{
			PublicAddress:     "127.0.0.1:0",
			ManagementAddress: "127.0.0.1:0",
			PublicHandler:     pubMux,
			ManagementHandler: http.NewServeMux(),
			ShutdownTimeout:   150 * time.Millisecond,
			OnReady: func(pubAddr, _ string) {
				readyCh <- pubAddr
			},
		})
	}()

	pubAddr := <-readyCh
	go func() {
		_, _ = http.Get("http://" + pubAddr + "/stuck")
	}()
	<-started
	cancel()

	select {
	case err := <-serveDone:
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("expected context.DeadlineExceeded on forced shutdown, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Serve did not enforce bounded shutdown timeout")
	}
}
