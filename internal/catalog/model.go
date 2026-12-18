// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/model.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Represent model versions, context limits and supported capabilities.
//
// Boundaries / invariants:
// No provider-level capability shortcut or silent unsupported fields.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test capability and historical version constraints.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"encoding/json"
	"hybrid-ai-gateway/internal/inference"
	"regexp"
	"strings"
	"time"
)

type Model struct {
	ID           string                 `json:"id"`
	TenantID     string                 `json:"-"`
	ProviderID   string                 `json:"provider_id"`
	ProjectID    string                 `json:"project_id,omitempty"`
	Name         string                 `json:"name"`
	Capabilities inference.Capabilities `json:"capabilities"`
	Visible      bool                   `json:"visible"`
	Active       bool                   `json:"active"`
	Revision     int64                  `json:"revision"`
	CreatedAt    time.Time              `json:"created_at"`
}
type UsageReporting string

const (
	UsageOptional    UsageReporting = "optional"
	UsageAvailable   UsageReporting = "available"
	UsageUnavailable UsageReporting = "unavailable"
)

func (u UsageReporting) Valid() bool {
	return u == UsageOptional || u == UsageAvailable || u == UsageUnavailable
}

type ModelVersion struct {
	ID             string                 `json:"id"`
	TenantID       string                 `json:"-"`
	ProviderID     string                 `json:"provider_id"`
	ModelID        string                 `json:"model_id"`
	Version        string                 `json:"version"`
	UpstreamModel  string                 `json:"-"`
	Capabilities   inference.Capabilities `json:"capabilities"`
	UsageReporting UsageReporting         `json:"usage_reporting"`
	Active         bool                   `json:"active"`
	Revision       int64                  `json:"revision"`
	CreatedAt      time.Time              `json:"created_at"`
}

func ValidCapabilities(c inference.Capabilities) bool {
	if (!c.Chat && !c.Embeddings) || c.ContextTokens < 1 || c.ContextTokens > 1_000_000_000 || c.MaxOutputTokens < 0 || c.MaxOutputTokens > c.ContextTokens {
		return false
	}
	if c.Chat && c.MaxOutputTokens == 0 {
		return false
	}
	if !c.Chat && (c.Streaming || c.Images || c.Audio || c.Tools || c.StructuredOutput || c.Sampling || c.Stop) {
		return false
	}
	return !c.EmbeddingDimensions || c.Embeddings
}
func CompatibleCapabilities(parent, child inference.Capabilities) bool {
	return ValidCapabilities(parent) && ValidCapabilities(child) && inference.EffectiveCapabilities(parent, child) == child
}
func SupportedParameters(c inference.Capabilities) []string {
	values := []string{}
	if c.Chat {
		values = append(values, "max_output_tokens")
	}
	if c.Sampling {
		values = append(values, "temperature", "top_p")
	}
	if c.Stop {
		values = append(values, "stop")
	}
	if c.EmbeddingDimensions {
		values = append(values, "dimensions")
	}
	return values
}
func validUpstreamModel(name string) bool {
	if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:/-]{0,199}$`).MatchString(name) {
		return false
	}
	for _, s := range strings.Split(name, "/") {
		if s == "" || s == "." || s == ".." {
			return false
		}
	}
	return true
}

func validVersionLabel(value string) bool {
	return regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,99}$`).MatchString(value)
}

func (v ModelVersion) MarshalJSON() ([]byte, error) {
	type metadata ModelVersion
	return json.Marshal(struct {
		metadata
		SupportedParameters []string `json:"supported_parameters"`
	}{metadata(v), SupportedParameters(v.Capabilities)})
}
