// FILE SPECIFICATION — L2 STANDARD
// Path: internal/provider/registry.go
// Milestone: M1
// Owner: M1-T02
//
// Purpose / responsibilities:
// Resolve registered adapter implementations for approved provider targets.
//
// Boundaries / invariants:
// No arbitrary URL dispatch or automatic fallback.
//
// Dependency boundary:
// Canonical request/response and normalized provider contracts; approved HTTP/SDK transport; no routing or billing implementation.
//
// Verification expectations:
// Test unknown adapter, duplicate registration and scope checks.
//
// Task requirement context: GW-M1-T02-R01, GW-M1-T02-R02
// Task prerequisites: M1-T01
// References: tasks/M1-PROVIDER-INFERENCE/M1-T02-PROVIDER-ADAPTERS/TASK.md, docs/API_CONTRACTS.md, docs/DATA_CONTRACTS.md, docs/FAILURE_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package provider

import (
	"hybrid-ai-gateway/internal/inference"
	"sync"
)

type Registry struct {
	mu      sync.RWMutex
	clients map[inference.Identity]*Client
}

func NewRegistry() *Registry { return &Registry{clients: make(map[inference.Identity]*Client)} }
func (r *Registry) Register(c *Client) error {
	if c == nil {
		return Failure("invalid_adapter", 400, inference.NotSent)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.clients == nil {
		r.clients = make(map[inference.Identity]*Client)
	}
	id := c.Target().Identity
	if _, ok := r.clients[id]; ok {
		return Failure("duplicate_target", 409, inference.NotSent)
	}
	r.clients[id] = c
	return nil
}
func (r *Registry) Resolve(id inference.Identity) (*Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	c, ok := r.clients[id]
	if !ok {
		return nil, Failure("unknown_target", 404, inference.NotSent)
	}
	return c, nil
}
