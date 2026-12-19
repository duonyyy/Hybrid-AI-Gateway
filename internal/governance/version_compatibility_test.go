// M2-T03: persisted policies must survive the canonical M1 JSON spelling repair.
package governance

import (
	"crypto/sha256"
	"encoding/json"
	"testing"

	db "hybrid-ai-gateway/queries/routing/db"
)

func TestHistoricalPolicyVersion(t *testing.T) {
	// Exact serialization written before M1 corrected the capability field names.
	const historical = `{"aliases":["assistant"],"allowed_providers":["10000000-0000-4000-8000-000000000001"],"allowed_models":["10000000-0000-4000-8000-000000000002"],"allowed_endpoints":["10000000-0000-4000-8000-000000000004"],"candidates":[{"provider_id":"10000000-0000-4000-8000-000000000001","model_id":"10000000-0000-4000-8000-000000000002","model_version_id":"10000000-0000-4000-8000-000000000003","endpoint_id":"10000000-0000-4000-8000-000000000004","pricing_id":"10000000-0000-4000-8000-000000000005"}],"local_only":true,"allow_cloud":false,"regions":["vn"],"required_capabilities":{"embedding__dimensions":false,"chat":true,"embeddings":false,"streaming":false,"images":false,"audio":false,"tools":false,"structured__output":false,"sampling":false,"stop":false,"context__tokens":4096,"max__output__tokens":512},"strategies":["direct"],"fallback_endpoints":null}`
	current, err := json.Marshal(validSpec())
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range [][]byte{[]byte(historical), current} {
		digest := sha256.Sum256(raw)
		// jsonb reorders object keys; raw DB bytes are not the hash input.
		var document map[string]any
		if err := json.Unmarshal(raw, &document); err != nil {
			t.Fatal(err)
		}
		reordered, err := json.Marshal(document)
		if err != nil {
			t.Fatal(err)
		}
		row := db.RoutingPolicyVersion{Spec: reordered, Digest: digest[:]}
		v, err := versionRow(row)
		if err != nil {
			t.Fatalf("stored policy unreadable: %v", err)
		}
		if v.Spec.RequiredCapabilities.ContextTokens != 4096 {
			t.Fatal("capabilities lost")
		}
		document["aliases"] = []string{"changed"}
		row.Spec, _ = json.Marshal(document)
		if _, err := versionRow(row); err == nil {
			t.Fatal("changed policy accepted with original digest")
		}
		row.Spec = reordered
		row.Digest = make([]byte, 32)
		if _, err := versionRow(row); err == nil {
			t.Fatal("invalid digest accepted")
		}
	}
}
