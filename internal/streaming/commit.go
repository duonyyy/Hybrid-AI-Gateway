// FILE SPECIFICATION — L2 STANDARD
// Path: internal/streaming/commit.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Track irreversible downstream response commitment on headers, bytes or flush.
//
// Boundaries / invariants:
// Never reset commitment or switch model after commit.
//
// Dependency boundary:
// Canonical stream events, transport framing and commitment contracts; no retry or settlement ownership.
//
// Contract:
// Downstream write/header/flush events -> irreversible commitment state.
//
// Verification expectations:
// Test header-only, flush and postcommit errors.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package streaming

import "net/http"

// Writer tracks irreversible operations. Header map mutation alone is reversible.
// All writer methods are used by the handler goroutine only.
type Writer struct {
	http.ResponseWriter
	HeadersWritten bool
	BodyWritten    bool
	Flushed        bool
}

func (w *Writer) Committed() bool {
	return w.HeadersWritten || w.BodyWritten || w.Flushed
}

func (w *Writer) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (w *Writer) WriteHeader(status int) {
	// Informational responses do not commit the final response. Switching protocols does.
	if status >= 100 && status < 200 && status != http.StatusSwitchingProtocols {
		w.ResponseWriter.WriteHeader(status)
		return
	}
	if w.HeadersWritten {
		return
	}
	w.HeadersWritten = true
	w.ResponseWriter.WriteHeader(status)
}

func (w *Writer) Write(data []byte) (int, error) {
	if !w.HeadersWritten {
		w.WriteHeader(http.StatusOK)
	}
	// A failed write may have sent a prefix. Conservatively record the attempt.
	w.BodyWritten = true
	return w.ResponseWriter.Write(data)
}

func (w *Writer) FlushError() error {
	if !w.HeadersWritten {
		w.WriteHeader(http.StatusOK)
	}
	w.Flushed = true
	return http.NewResponseController(w.ResponseWriter).Flush()
}

func (w *Writer) Flush() { _ = w.FlushError() }
