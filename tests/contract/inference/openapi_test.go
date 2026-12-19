package inference_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"hybrid-ai-gateway/internal/inference"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

func TestCanonicalSchemaAgreement(t *testing.T) {
	for _, tc := range []struct {
		name  string
		value any
	}{
		{"Capabilities", inference.Capabilities{Chat: true}},
		{"Target", inference.Target{Identity: inference.Identity{ProviderID: "p", ModelID: "m", Version: "v", EndpointID: "e"}}},
		{"ResponseCommitment", inference.ResponseCommitment{HeadersWritten: true}},
		{"Cancellation", inference.Cancellation{Requested: true, Dispatch: inference.PossiblySent}},
		{"StreamEvent", inference.StreamEvent{Kind: inference.TerminalSuccess}},
		{"StreamEvent", inference.StreamEvent{Kind: inference.Finish, FinishReason: inference.FinishStop}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}
			validateWire(t, tc.name, data)
		})
	}
}

func validateWire(t *testing.T, name string, data []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "api", "openapi", "inference.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var document any
	if json.Unmarshal(raw, &document) != nil {
		t.Fatal("invalid OpenAPI JSON/YAML")
	}
	compiler := jsonschema.NewCompiler()
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	const resource = "urn:gateway:openapi"
	if err := compiler.AddResource(resource, document); err != nil {
		t.Fatal(err)
	}
	schema, err := compiler.Compile(resource + "#/components/schemas/" + name)
	if err != nil {
		t.Fatal(err)
	}
	var value any
	if json.Unmarshal(data, &value) != nil {
		t.Fatal("invalid payload JSON")
	}
	if err := schema.Validate(value); err != nil {
		t.Fatal(err)
	}
}

func TestOpenAPIWireAgreement(t *testing.T) {
	request := `{"model":"fixture","messages":[{"role":"user","content":"fixture"}],"max_tokens":8}`
	validateWire(t, "OpenAIChatRequest", []byte(request))
	fixture := newIntegration(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"id":"fixture-upstream","choices":[{"index":0,"message":{"role":"assistant","content":"fixture"},"finish_reason":"stop"}]}`)
	})
	gateway := httptest.NewServer(fixture.handler)
	defer gateway.Close()
	_, body := post(t, gateway.URL+"/v1/chat/completions", request)
	validateWire(t, "OpenAIChatResponse", []byte(body))
	_, body = post(t, gateway.URL+"/v1/chat/completions", `{"unknown":true}`)
	validateWire(t, "OpenAIError", []byte(body))
}
