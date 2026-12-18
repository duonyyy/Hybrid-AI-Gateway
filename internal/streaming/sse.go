// FILE SPECIFICATION — L2 STANDARD
// Path: internal/streaming/sse.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Parse and emit SSE with bounded buffering, correct framing and flush semantics.
//
// Boundaries / invariants:
// No hidden retry, unbounded buffers or silent malformed event success.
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
	"encoding/json"
	"io"
	"net/http"
	"time"
	"unicode/utf8"
)

// Encoder writes one bounded frame at a time without a queue or background writer.
// Provider parsing remains exclusively inside the existing provider adapters.
type Encoder struct {
	Writer        *Writer
	MaxFrameBytes int
	WriteTimeout  time.Duration
	closed        bool
}

func (e *Encoder) Frame(value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return e.Data(data)
}

func (e *Encoder) Data(data []byte) error {
	if e.closed {
		return ErrClosed
	}
	if len(data) > e.MaxFrameBytes {
		return ErrFrameTooLarge
	}
	if !utf8.Valid(data) {
		return ErrInvalidUTF8
	}
	// Data is JSON or the fixed [DONE] marker, never arbitrary multiline text.
	frame := make([]byte, 0, len(data)+8)
	frame = append(frame, "data: "...)
	frame = append(frame, data...)
	frame = append(frame, '\n', '\n')
	controller := http.NewResponseController(e.Writer)
	if err := controller.SetWriteDeadline(time.Now().Add(e.WriteTimeout)); err != nil {
		return err
	}
	e.Writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	e.Writer.Header().Set("Cache-Control", "no-cache")
	e.Writer.Header().Set("X-Accel-Buffering", "no")
	n, err := e.Writer.Write(frame)
	if err != nil {
		return err
	}
	if n != len(frame) {
		return io.ErrShortWrite
	}
	return controller.Flush()
}

func (e *Encoder) Done() error {
	if err := e.Data([]byte("[DONE]")); err != nil {
		return err
	}
	e.closed = true
	return nil
}
