package httpserver

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMiddlewareReplacesSpoofedRequestID(t *testing.T) {
	var seenID string
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenID = RequestIDFromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}), 1024)

	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	req.Header.Set("X-Request-ID", "spoofed-client-id")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	gotHeader := rec.Header().Get("X-Request-ID")
	if gotHeader == "" || gotHeader == "spoofed-client-id" {
		t.Fatalf("expected fresh server request id, got %q", gotHeader)
	}
	if seenID != gotHeader {
		t.Fatalf("context id %q != header id %q", seenID, gotHeader)
	}
}

func TestMiddlewareRejectsOversizeChunkedBody(t *testing.T) {
	var readErr error
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, readErr = io.ReadAll(r.Body)
		if readErr != nil {
			var maxErr *http.MaxBytesError
			if errors.As(readErr, &maxErr) {
				w.WriteHeader(http.StatusRequestEntityTooLarge)
				return
			}
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}), 128)

	srv := httptest.NewServer(h)
	defer srv.Close()

	// Pipe prevents Content-Length so net/http uses chunked transfer encoding.
	pr, pw := io.Pipe()
	go func() {
		_, _ = pw.Write(bytes.Repeat([]byte("a"), 512))
		_ = pw.Close()
	}()
	req, err := http.NewRequest(http.MethodPost, srv.URL, pr)
	if err != nil {
		t.Fatal(err)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413 for oversize chunked body, got %d (err=%v)", resp.StatusCode, readErr)
	}
}

func TestMiddlewareRecoversPanicPreCommitWithoutLeakingDetails(t *testing.T) {
	h := Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("secret-db-dsn-or-stack")
	}), 1024)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "secret-db-dsn") {
		t.Fatalf("panic payload leaked into HTTP response: %s", rec.Body.String())
	}
	var payload map[string]map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid json response: %v", err)
	}
	if payload["error"]["code"] != "internal_error" {
		t.Fatalf("unexpected error code: %+v", payload)
	}
}

func TestMiddlewarePreservesCommittedResponseOnPostCommitPanic(t *testing.T) {
	var tracker *ResponseTracker
	base := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tracker = w.(*ResponseTracker)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: partial\n\n"))
		panic("post-commit boom")
	})

	rec := httptest.NewRecorder()
	Middleware(base, 1024).ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/stream", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("expected committed 200 to be preserved, got %d", rec.Code)
	}
	if rec.Body.String() != "data: partial\n\n" {
		t.Fatalf("post-commit panic corrupted body: %q", rec.Body.String())
	}
	if tracker == nil || !tracker.Aborted() {
		t.Fatalf("expected tracker to mark response aborted")
	}
}

func TestServerRejectsOversizeHeaders(t *testing.T) {
	srv := New(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() { _ = srv.Serve(ln) }()
	defer srv.Close()

	req, err := http.NewRequest(http.MethodGet, "http://"+ln.Addr().String()+"/", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Oversize", strings.Repeat("x", 40<<10))
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusRequestHeaderFieldsTooLarge {
		t.Fatalf("expected 431 for oversize headers, got %d", resp.StatusCode)
	}
}
