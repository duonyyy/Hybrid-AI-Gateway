package httpserver

import (
	"bufio"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestResponseTrackerPreservesFlushAndResponseController(t *testing.T) {
	rec := httptest.NewRecorder()
	tracker := NewResponseTracker(rec)

	// Informational 1xx headers must not lock out final status commitment.
	tracker.WriteHeader(http.StatusEarlyHints)
	if tracker.Committed() {
		t.Fatalf("1xx status must not mark final response committed")
	}

	ctrl := http.NewResponseController(tracker)
	if err := ctrl.Flush(); err != nil {
		t.Fatalf("ResponseController.Flush failed through tracker: %v", err)
	}
	if !rec.Flushed || !tracker.Committed() {
		t.Fatalf("expected flush to reach underlying writer and mark committed")
	}

	// Second WriteHeader after commit must be ignored safely.
	tracker.WriteHeader(http.StatusInternalServerError)
	if tracker.Status() != http.StatusOK {
		t.Fatalf("expected status 200 preserved, got %d", tracker.Status())
	}
}

func TestResponseTrackerUnsupportedCapabilitiesFailCleanly(t *testing.T) {
	type minimalWriter struct{ http.ResponseWriter }
	rec := httptest.NewRecorder()
	tracker := NewResponseTracker(minimalWriter{rec})

	if _, ok := any(tracker).(http.Hijacker); ok {
		t.Fatalf("tracker should not advertise http.Hijacker")
	}
	ctrl := http.NewResponseController(tracker)
	err := ctrl.SetWriteDeadline(time.Now().Add(time.Second))
	if err == nil {
		t.Fatalf("expected ErrNotSupported for SetWriteDeadline on recorder")
	}
	if err := ctrl.Flush(); !errors.Is(err, http.ErrNotSupported) {
		t.Fatalf("flush must propagate unsupported transport, got %v", err)
	}
}

type hijackRecorder struct {
	http.ResponseWriter
}

func (hijackRecorder) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	return nil, nil, net.ErrClosed
}

func TestResponseControllerUnwrapsOnlyKnownInterfaces(t *testing.T) {
	rec := httptest.NewRecorder()
	tracker := NewResponseTracker(hijackRecorder{rec})
	ctrl := http.NewResponseController(tracker)
	_, _, err := ctrl.Hijack()
	if err != net.ErrClosed {
		t.Fatalf("expected unwrapped Hijack to return net.ErrClosed, got %v", err)
	}
}
