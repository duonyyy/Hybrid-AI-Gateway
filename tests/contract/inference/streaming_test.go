// FILE SPECIFICATION — L2 STANDARD
// Path: tests/contract/inference/streaming_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify SSE wire framing, commitment and terminal behavior.
//
// Boundaries / invariants:
// No postcommit retry or misleading settlement success.
//
// Dependency boundary:
// Owning public contracts and appropriate real dependencies or explicitly controlled fixtures; no production side effects.
//
// Verification expectations:
// Test fragmented events, disconnect, slow client and unknown usage.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package inference_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestFragmentedUTF8AndToolSSE(t *testing.T) {
	fixture := newIntegration(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		frames := []string{
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"Tiếng Việt\"},\"finish_reason\":null}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{\"tool_calls\":[{\"index\":0,\"id\":\"call\",\"type\":\"function\",\"function\":{\"name\":\"lookup\",\"arguments\":\"{}\"}}]},\"finish_reason\":null}]}\n\n",
			"data: {\"choices\":[{\"index\":0,\"delta\":{},\"finish_reason\":\"tool_calls\"}]}\n\n",
			"data: {\"choices\":[],\"usage\":{\"prompt_tokens\":0,\"completion_tokens\":2}}\n\n",
			"data: [DONE]\n\n",
		}
		for _, frame := range frames {
			for _, b := range []byte(frame) {
				if _, err := w.Write([]byte{b}); err != nil {
					return
				}
				if err := http.NewResponseController(w).Flush(); err != nil {
					return
				}
			}
		}
	})
	gateway := httptest.NewServer(fixture.handler)
	defer gateway.Close()
	response, body := post(t, gateway.URL+"/v1/chat/completions", `{"model":"fixture","messages":[{"role":"user","content":"fixture"}],"stream":true,"stream_options":{"include_usage":true}}`)
	if response.StatusCode != 200 || !strings.Contains(body, "Tiếng Việt") || !strings.Contains(body, "tool_calls") || !strings.Contains(body, `"prompt_tokens":0`) || strings.Count(body, "[DONE]") != 1 {
		t.Fatalf("SSE mismatch %s", body)
	}
	if fixture.calls.Load() != 1 {
		t.Fatal("fragmentation retried upstream")
	}
}

func TestDisconnectCancelsAndCleansUp(t *testing.T) {
	stopped := make(chan struct{})
	fixture := newIntegration(t, func(w http.ResponseWriter, r *http.Request) {
		defer close(stopped)
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, "data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"fixture\"},\"finish_reason\":null}]}\n\n")
		http.NewResponseController(w).Flush()
		<-r.Context().Done()
	})
	gateway := httptest.NewServer(fixture.handler)
	defer gateway.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, gateway.URL+"/v1/chat/completions", strings.NewReader(`{"model":"fixture","messages":[{"role":"user","content":"fixture"}],"stream":true}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	first := make([]byte, 16)
	if _, err := response.Body.Read(first); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("upstream body/goroutine leaked")
	}
	if fixture.calls.Load() != 1 {
		t.Fatal("disconnect caused replay")
	}
}
