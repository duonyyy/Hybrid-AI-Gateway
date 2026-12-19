// M1 compatibility regression: canonical JSON changes must preserve M2 DB shape.
package catalog

import (
	"encoding/json"
	"testing"

	"hybrid-ai-gateway/internal/inference"
)

func TestCapabilityStoragePreservesExistingSchema(t *testing.T) {
	want := inference.Capabilities{Chat: true, Streaming: true, Tools: true, StructuredOutput: true, ContextTokens: 8192, MaxOutputTokens: 1024}
	raw := marshalCaps(want)
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	keys := []string{"chat", "embeddings", "streaming", "images", "audio", "tools", "structured__output", "sampling", "stop", "embedding__dimensions", "context__tokens", "max__output__tokens"}
	if len(fields) != len(keys) {
		t.Fatalf("unexpected storage shape: %s", raw)
	}
	for _, key := range keys {
		if _, exists := fields[key]; !exists {
			t.Fatalf("missing persisted field %s", key)
		}
	}
	if got := parseCaps(raw); got != want {
		t.Fatalf("storage round trip lost capabilities: got=%+v want=%+v", got, want)
	}
}
