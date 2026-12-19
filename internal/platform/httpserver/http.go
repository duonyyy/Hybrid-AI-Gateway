// Package httpserver provides shared bounded HTTP listener defaults and middleware.
package httpserver

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/http"
	"time"
)

type requestIDKey struct{}

// New returns an HTTP server configured with bounded headers and idle/read timeouts.
func New(handler http.Handler) *http.Server {
	return &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    32 << 10,
	}
}

// Middleware wraps next with a server-generated request ID, bounded request body,
// response commitment tracking, and panic recovery that preserves committed streams.
func Middleware(next http.Handler, maxBodyBytes int64) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := RequestIDFromContext(r.Context())
		if id == "" {
			var err error
			id, err = newUUID()
			if err != nil {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":{"code":"unavailable","message":"request identity unavailable"}}`))
				return
			}
		}
		w.Header().Set("X-Request-ID", id)
		ctx := WithRequestID(r.Context(), id)
		r = r.WithContext(ctx)
		if maxBodyBytes > 0 && r.Body != nil {
			r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
		}

		tracker, ok := w.(*ResponseTracker)
		if !ok {
			tracker = NewResponseTracker(w)
		}
		defer func() {
			if rec := recover(); rec != nil {
				if !tracker.Committed() {
					tracker.Header().Set("Content-Type", "application/json")
					tracker.WriteHeader(http.StatusInternalServerError)
					_, _ = tracker.Write([]byte(`{"error":{"code":"internal_error","message":"internal server error"}}`))
					return
				}
				tracker.MarkAborted()
			}
		}()

		next.ServeHTTP(tracker, r)
	})
}

// WithRequestID attaches the server-assigned request ID to ctx.
func WithRequestID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, requestIDKey{}, id)
}

// RequestIDFromContext returns the server-assigned request ID from ctx, if present.
func RequestIDFromContext(ctx context.Context) string {
	id, _ := ctx.Value(requestIDKey{}).(string)
	return id
}

// ResponseTracker tracks response status, irreversible commitment, and post-commit aborts
// while preserving http.ResponseController access via Unwrap.
type ResponseTracker struct {
	w         http.ResponseWriter
	status    int
	committed bool
	aborted   bool
}

// NewResponseTracker wraps w to observe response status and commitment.
func NewResponseTracker(w http.ResponseWriter) *ResponseTracker {
	return &ResponseTracker{w: w, status: http.StatusOK}
}

func (t *ResponseTracker) Unwrap() http.ResponseWriter { return t.w }
func (t *ResponseTracker) Header() http.Header         { return t.w.Header() }

func (t *ResponseTracker) WriteHeader(status int) {
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		t.w.WriteHeader(status)
		return
	}
	if t.committed {
		return
	}
	t.status = status
	t.committed = true
	t.w.WriteHeader(status)
}

func (t *ResponseTracker) Write(data []byte) (int, error) {
	if !t.committed {
		t.WriteHeader(http.StatusOK)
	}
	return t.w.Write(data)
}

func (t *ResponseTracker) FlushError() error {
	if !t.committed {
		t.WriteHeader(http.StatusOK)
	}
	return http.NewResponseController(t.w).Flush()
}

func (t *ResponseTracker) Flush() { _ = t.FlushError() }

func (t *ResponseTracker) Status() int     { return t.status }
func (t *ResponseTracker) Committed() bool { return t.committed }
func (t *ResponseTracker) Aborted() bool   { return t.aborted }
func (t *ResponseTracker) MarkAborted()    { t.aborted = true }

func newUUID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}
