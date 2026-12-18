// FILE SPECIFICATION — L2 STANDARD
// Path: internal/streaming/sse_test.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Verify sse.go: parse and emit SSE with bounded buffering, correct framing and flush semantics.
//
// Boundaries / invariants:
// Preserve the production contract: No hidden retry, unbounded buffers or silent malformed event success. Fixtures must not be reported as runtime evidence.
//
// Dependency boundary:
// Canonical stream events, transport framing and commitment contracts; no retry or settlement ownership.
//
// Verification expectations:
// Test fragmented UTF-8, tool deltas, slow consumer and disconnect.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package streaming

import (
	"bytes"
	"errors"
	"io"
	"net/http/httptest"
	"testing"
	"time"
)

type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines int
}

func (w *deadlineRecorder) SetWriteDeadline(time.Time) error { w.deadlines++; return nil }

type brokenWriter struct{ *deadlineRecorder }

func (w *brokenWriter) Write(p []byte) (int, error) { return 0, io.ErrClosedPipe }

func TestEncoderFrames(t *testing.T) {
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	writer := &Writer{ResponseWriter: recorder}
	encoder := &Encoder{Writer: writer, MaxFrameBytes: 128, WriteTimeout: time.Second}
	if err := encoder.Frame(map[string]string{"text": "Tiếng Việt\nnext"}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(recorder.Body.Bytes(), []byte("Tiếng Việt")) || !bytes.HasSuffix(recorder.Body.Bytes(), []byte("\n\n")) {
		t.Fatal("invalid UTF-8 framing")
	}
	if !recorder.Flushed || !writer.Flushed {
		t.Fatal("flush not tracked")
	}
	if err := encoder.Done(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(encoder.Done(), ErrClosed) {
		t.Fatal("double terminal")
	}
}

func TestEncoderBoundsAndDisconnect(t *testing.T) {
	recorder := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	encoder := &Encoder{Writer: &Writer{ResponseWriter: recorder}, MaxFrameBytes: 8, WriteTimeout: time.Second}
	if !errors.Is(encoder.Data(bytes.Repeat([]byte("x"), 9)), ErrFrameTooLarge) {
		t.Fatal("unbounded frame")
	}
	if encoder.Writer.Committed() {
		t.Fatal("oversize frame committed")
	}
	if !errors.Is(encoder.Data([]byte{0xff}), ErrInvalidUTF8) {
		t.Fatal("invalid UTF-8 accepted")
	}
	encoder.Writer = &Writer{ResponseWriter: &brokenWriter{recorder}}
	if !errors.Is(encoder.Data([]byte("{}")), io.ErrClosedPipe) {
		t.Fatal("write error swallowed")
	}
}

// The writer blocks the producer directly. There is no queue to accumulate frames.
type slowWriter struct {
	*deadlineRecorder
	entered chan struct{}
	release chan struct{}
}

func (w *slowWriter) Write(p []byte) (int, error) {
	w.entered <- struct{}{}
	<-w.release
	return w.ResponseRecorder.Write(p)
}

func TestSynchronousBackpressure(t *testing.T) {
	writer := &slowWriter{deadlineRecorder: &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}, entered: make(chan struct{}, 2), release: make(chan struct{})}
	encoder := &Encoder{Writer: &Writer{ResponseWriter: writer}, MaxFrameBytes: 128, WriteTimeout: time.Second}
	done := make(chan error, 1)
	go func() {
		if err := encoder.Frame(map[string]string{"text": "first"}); err != nil {
			done <- err
			return
		}
		done <- encoder.Frame(map[string]string{"text": "second"})
	}()
	<-writer.entered
	select {
	case <-writer.entered:
		close(writer.release)
		t.Fatal("producer bypassed blocked write")
	case <-time.After(time.Millisecond):
	}
	close(writer.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}
