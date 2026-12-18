package identity

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestKeyEntropyParsingAndVerification(t *testing.T) {
	seen := map[string]bool{}
	for range 1000 {
		secret, id, digest, err := generateKey()
		if err != nil {
			t.Fatal(err)
		}
		if seen[id] || seen[secret.Reveal()] {
			t.Fatal("duplicate random credential")
		}
		seen[id] = true
		seen[secret.Reveal()] = true
		gotID, gotDigest, err := parseKey(secret.Reveal())
		if err != nil || gotID != id || !verifyDigest(digest, gotDigest) {
			t.Fatal("valid key rejected")
		}
		wrong := sha256.Sum256([]byte(secret.Reveal() + "x"))
		if verifyDigest(digest, wrong) {
			t.Fatal("wrong key accepted")
		}
	}
	for _, raw := range []string{"", "Bearer abc", "hgw1_", "hgw1_00000000-0000-0000-0000-000000000000_" + strings.Repeat("A", 43), strings.Repeat("a", 4096)} {
		if _, _, err := parseKey(raw); err == nil {
			t.Fatal("malformed credential accepted")
		}
	}
}
func TestCredentialRedaction(t *testing.T) {
	secret, _, _, err := generateKey()
	if err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("test", "credential", secret)
	encoded, _ := json.Marshal(map[string]any{"credential": secret})
	outputs := []string{fmt.Sprint(secret), fmt.Sprintf("%+v", secret), fmt.Sprintf("%#v", secret), fmt.Sprintf("%q", secret), string(encoded), log.String()}
	for _, out := range outputs {
		if strings.Contains(out, secret.Reveal()) || !strings.Contains(out, "REDACTED") {
			t.Fatal("credential redaction failed")
		}
	}
}

func TestMetadataTimesAreUTC(t *testing.T) {
	local := time.Date(2026, 12, 3, 12, 0, 0, 0, time.FixedZone("offset", 7*60*60))
	converted := utcTime(&local)
	if converted.Location() != time.UTC || !converted.Equal(local) || local.Location() == time.UTC {
		t.Fatal("timestamp conversion failed")
	}
}
