package audit

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"hybrid-ai-gateway/internal/platform/httpserver"
	"hybrid-ai-gateway/internal/tenant"
)

func TestAuditPreservesServerRequestID(t *testing.T) {
	const id = "10000000-0000-4000-8000-000000000001"
	r := httptest.NewRequest(http.MethodGet, "/admin/v1/audit", nil)
	r = r.WithContext(httpserver.WithRequestID(r.Context(), id))
	r.Header.Set("X-Request-ID", "client-spoof")
	w := httptest.NewRecorder()
	Correlate(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if tenant.CorrelationID(r.Context()) != id {
			t.Error("audit correlation differs from trusted request ID")
		}
	})).ServeHTTP(w, r)
	if w.Header().Get("X-Request-ID") != id {
		t.Fatal("response ID differs from telemetry")
	}
}
