package cache

import (
	"context"
	"errors"
	"net"
	"strings"
	"testing"
	"time"
)

func TestOpenRejectsInvalidURLs(t *testing.T) {
	for _, raw := range []string{
		"",
		"http://127.0.0.1:6379",
		"redis://",
		"not-a-url",
	} {
		if _, err := Open(context.Background(), raw); !errors.Is(err, ErrInvalid) {
			t.Fatalf("expected ErrInvalid for %q, got %v", raw, err)
		}
	}
}

func TestOpenFailsClosedOnUnavailableServerAndRedactsSecret(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	closedAddr := ln.Addr().String()
	_ = ln.Close()

	secretURL := "redis://:super-secret-password@" + closedAddr + "/0"
	_, err = Open(context.Background(), secretURL, Options{DialTimeout: 100 * time.Millisecond})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	if strings.Contains(err.Error(), "super-secret-password") {
		t.Fatalf("cache error leaked password: %v", err)
	}
}

func TestOpenFailsOnSlowHangingServerTimeout(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	accepted := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			accepted <- conn
		}
	}()

	start := time.Now()
	_, err = Open(context.Background(), "redis://"+ln.Addr().String()+"/0", Options{
		DialTimeout:  80 * time.Millisecond,
		ReadTimeout:  80 * time.Millisecond,
		WriteTimeout: 80 * time.Millisecond,
	})
	elapsed := time.Since(start)
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on hanging RESP server, got %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("Open exceeded bounded timeout: %s", elapsed)
	}
	select {
	case conn := <-accepted:
		_ = conn.Close()
	default:
	}
}

func TestClientValidationAndNilSafety(t *testing.T) {
	var c *Client
	if err := c.Ping(context.Background()); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("expected ErrUnavailable on nil ping, got %v", err)
	}
	if err := c.Close(); err != nil {
		t.Fatalf("expected nil Close on nil client, got %v", err)
	}
	if _, err := c.Get(context.Background(), " "); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid on empty key Get, got %v", err)
	}
	if err := c.Set(context.Background(), "k", []byte("v"), 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid on non-positive TTL, got %v", err)
	}
	if err := c.Delete(context.Background(), ""); !errors.Is(err, ErrInvalid) {
		t.Fatalf("expected ErrInvalid on empty key Delete, got %v", err)
	}
}
