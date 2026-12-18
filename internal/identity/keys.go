// FILE SPECIFICATION — L2 STANDARD
// Path: internal/identity/keys.go
// Milestone: M2
// Owner: M2-T01
//
// Purpose / responsibilities:
// Generate high-entropy keys and define hash/HMAC verification and lifecycle.
//
// Boundaries / invariants:
// Never persist plaintext keys or compare secrets unsafely.
//
// Dependency boundary:
// Scoped tenant context, cryptographic verification and persistence; no routing or provider dispatch.
//
// Verification expectations:
// Test entropy source failure, verification and rotation.
//
// Task requirement context: GW-M2-T01-R01, GW-M2-T01-R02
// Task prerequisites: M0-T04
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T01-TENANT-IDENTITY/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"strings"
	"time"

	"hybrid-ai-gateway/internal/tenant"
)

// Secret makes accidental formatting, JSON and structured logging safe. Reveal
// is deliberately explicit and is used only by the issuance HTTP response.
type Secret struct{ value string }

func (Secret) String() string               { return "[REDACTED]" }
func (Secret) GoString() string             { return "[REDACTED]" }
func (Secret) LogValue() slog.Value         { return slog.StringValue("[REDACTED]") }
func (Secret) MarshalJSON() ([]byte, error) { return json.Marshal("[REDACTED]") }
func (Secret) MarshalText() ([]byte, error) { return []byte("[REDACTED]"), nil }
func (s Secret) Reveal() string             { return s.value }

type Key struct {
	ID        string     `json:"id"`
	TenantID  string     `json:"tenant_id"`
	ProjectID string     `json:"project_id,omitempty"`
	Scopes    []string   `json:"scopes"`
	CreatedAt time.Time  `json:"created_at"`
	ExpiresAt *time.Time `json:"expires_at,omitempty"`
	RevokedAt *time.Time `json:"revoked_at,omitempty"`
}

type credential struct {
	key    Key
	digest [32]byte
}

// SHA-256 is appropriate here because the input is 256 cryptographically random
// bits, not a human password. Hash the entire versioned token to bind its ID.
func generateKey() (Secret, string, [32]byte, error) {
	id, err := tenant.NewID()
	if err != nil {
		return Secret{}, "", [32]byte{}, err
	}
	var entropy [32]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return Secret{}, "", [32]byte{}, tenant.ErrUnavailable
	}
	raw := "hgw1_" + id + "_" + base64.RawURLEncoding.EncodeToString(entropy[:])
	return Secret{raw}, id, sha256.Sum256([]byte(raw)), nil
}

func parseKey(raw string) (string, [32]byte, error) {
	if len(raw) != 85 || !strings.HasPrefix(raw, "hgw1_") || raw[41] != '_' || !tenant.ValidID(raw[5:41]) {
		return "", [32]byte{}, tenant.ErrUnauthenticated
	}
	b, err := base64.RawURLEncoding.Strict().DecodeString(raw[42:])
	if err != nil || len(b) != 32 {
		return "", [32]byte{}, tenant.ErrUnauthenticated
	}
	return raw[5:41], sha256.Sum256([]byte(raw)), nil
}

func verifyDigest(expected, actual [32]byte) bool {
	return subtle.ConstantTimeCompare(expected[:], actual[:]) == 1
}
