// FILE SPECIFICATION — L2 STANDARD
// Path: internal/streaming/commit_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify commit.go: track irreversible downstream response commitment on headers, bytes or flush.
//
// Boundaries / invariants:
// Preserve the production contract: Never reset commitment or switch model after commit. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical stream events, transport framing and commitment contracts; no retry or settlement ownership.
//
// Verification expectations:
// Test header-only, flush and postcommit errors.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package streaming

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCommitOperations(t *testing.T) {
	for _, operation := range []string{"header", "body", "flush"} {
		t.Run(operation, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			writer := &Writer{ResponseWriter: recorder}
			writer.Header().Set("X-Fixture", "value")
			if writer.Committed() {
				t.Fatal("header mutation committed")
			}
			switch operation {
			case "header":
				writer.WriteHeader(204)
			case "body":
				_, _ = writer.Write([]byte("body"))
			case "flush":
				if err := http.NewResponseController(writer).Flush(); err != nil {
					t.Fatal(err)
				}
			}
			if !writer.Committed() {
				t.Fatal("operation failed to commit")
			}
			writer.WriteHeader(500)
			if recorder.Code == 500 {
				t.Fatal("committed status replaced")
			}
		})
	}
}

func TestInformationalHeaders(t *testing.T) {
	writer := &Writer{ResponseWriter: httptest.NewRecorder()}
	writer.WriteHeader(103)
	if writer.Committed() {
		t.Fatal("informational response committed final headers")
	}
	writer.WriteHeader(200)
	if !writer.Committed() {
		t.Fatal("final headers untracked")
	}
}
