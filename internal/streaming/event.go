// FILE SPECIFICATION — L2 STANDARD
// Path: internal/streaming/event.go
// Milestone: M1
// Owner: M1-T03
//
// Purpose / responsibilities:
// Define normalized ordered delta, tool, finish, usage and terminal events.
//
// Boundaries / invariants:
// Terminal inference event is not proof financial settlement is final.
//
// Dependency boundary:
// Canonical stream events, transport framing and commitment contracts; no retry or settlement ownership.
//
// Verification expectations:
// Test event validation, usage presence and ordering.
//
// Task requirement context: GW-M1-T03-R01, GW-M1-T03-R02
// Task prerequisites: M1-T01, M1-T02
// References: tasks/M1-PROVIDER-INFERENCE/M1-T03-STREAMING-AND-API/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package streaming

import "errors"

var ErrFrameTooLarge = errors.New("stream frame exceeds configured bound")
var ErrInvalidUTF8 = errors.New("stream frame contains invalid UTF-8")
var ErrClosed = errors.New("stream already terminated")
