// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/provider.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Represent provider identity, configuration and secret references.
//
// Boundaries / invariants:
// No plaintext credential disclosure or dispatch behavior.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test valid references and safe deactivation.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"time"

	"hybrid-ai-gateway/internal/tenant"
)

type Kind string

const (
	OpenAI     Kind = "openai"
	Anthropic  Kind = "anthropic"
	Gemini     Kind = "gemini"
	VLLM       Kind = "vllm"
	SGLang     Kind = "sglang"
	Ollama     Kind = "ollama"
	Compatible Kind = "openai-compatible"
)

func (k Kind) Valid() bool {
	switch k {
	case OpenAI, Anthropic, Gemini, VLLM, SGLang, Ollama, Compatible:
		return true
	}
	return false
}
func (k Kind) Cloud() bool { return k == OpenAI || k == Anthropic || k == Gemini }

type Provider struct {
	ID        string    `json:"id"`
	TenantID  string    `json:"-"`
	Name      string    `json:"name"`
	Kind      Kind      `json:"kind"`
	Active    bool      `json:"active"`
	Revision  int64     `json:"revision"`
	CreatedAt time.Time `json:"created_at"`
}
type CredentialReference struct {
	ID         string    `json:"id"`
	TenantID   string    `json:"-"`
	ProviderID string    `json:"provider_id"`
	Reference  string    `json:"-"`
	Active     bool      `json:"active"`
	Revision   int64     `json:"revision"`
	CreatedAt  time.Time `json:"created_at"`
}

func (c CredentialReference) String() string {
	return fmt.Sprintf("credential reference %s [REDACTED]", c.ID)
}
func (c CredentialReference) GoString() string { return c.String() }

// Credential is a recoverable provider secret supplied only by SecretResolver.
// It is never a persistence DTO. Explicit Reveal is restricted to client setup.
type Credential struct{ value string }

func NewCredential(value string) (Credential, error) {
	if value == "" || len(value) > 8192 || strings.ContainsAny(value, "\r\n\x00") {
		return Credential{}, tenant.ErrInvalid
	}
	return Credential{value}, nil
}
func (Credential) String() string               { return "[REDACTED]" }
func (Credential) GoString() string             { return "[REDACTED]" }
func (Credential) LogValue() slog.Value         { return slog.StringValue("[REDACTED]") }
func (Credential) MarshalJSON() ([]byte, error) { return json.Marshal("[REDACTED]") }
func (c Credential) Reveal() string             { return c.value }

func validReference(tid, pid, ref string) bool {
	prefix := "secret://" + tid + "/" + pid + "/"
	return strings.HasPrefix(ref, prefix) && regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`).MatchString(strings.TrimPrefix(ref, prefix))
}
