// Package admin_test verifies the M2 management wire contract and registered routes.
package admin_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"hybrid-ai-gateway/internal/audit"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/governance"
	"hybrid-ai-gateway/internal/identity"
	"hybrid-ai-gateway/internal/tenant"
	db "hybrid-ai-gateway/queries/routing/db"
)

func contract(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile("../../../api/openapi/admin-m2.yaml")
	if err != nil {
		t.Fatal(err)
	}
	var d map[string]any
	if err = json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if d["openapi"] != "3.1.0" {
		t.Fatal("missing executable M2 OpenAPI contract")
	}
	return d
}
func validate(t *testing.T, d map[string]any, name string, value any) {
	t.Helper()
	c := jsonschema.NewCompiler()
	if err := c.AddResource("https://gateway.invalid/admin", d); err != nil {
		t.Fatal(err)
	}
	s, err := c.Compile("https://gateway.invalid/admin#/components/schemas/" + name)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err = json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if err = s.Validate(v); err != nil {
		t.Fatal(err)
	}
}
func TestM2RegisteredRoutesAndAuthentication(t *testing.T) {
	d := contract(t)
	mux := http.NewServeMux()
	(&tenant.Handler{}).Register(mux)
	(&identity.Handler{}).Register(mux)
	(&catalog.Handler{}).Register(mux)
	(&governance.Handler{}).Register(mux)
	audit.Register(mux, nil)
	count := 0
	for path, item := range d["paths"].(map[string]any) {
		if !strings.HasPrefix(path, "/admin/v1/") && path != "/v1/models" {
			t.Fatalf("out of M2 scope: %s", path)
		}
		for method, raw := range item.(map[string]any) {
			count++
			op := raw.(map[string]any)
			if op["x-required-scope"] == "" {
				t.Fatal("missing scope")
			}
			url := strings.ReplaceAll(strings.ReplaceAll(path, "{id}", "11111111-1111-4111-8111-111111111111"), "{version}", "22222222-2222-4222-8222-222222222222")
			r := httptest.NewRequest(strings.ToUpper(method), url, nil)
			_, pattern := mux.Handler(r)
			if pattern != strings.ToUpper(method)+" "+path {
				t.Fatalf("contract route %s %s has no exact handler: %s", method, path, pattern)
			}
			w := httptest.NewRecorder()
			mux.ServeHTTP(w, r)
			if w.Code != 401 {
				t.Fatalf("unauthenticated %s %s: %d", method, path, w.Code)
			}
			var v any
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
			validate(t, d, "Error", v)
		}
	}
	if count != 38 {
		t.Fatalf("registered route count %d; review coverage", count)
	}
	// Compile the complete schema set, so broken references fail even without a DTO fixture.
	for name := range d["components"].(map[string]any)["schemas"].(map[string]any) {
		c := jsonschema.NewCompiler()
		if err := c.AddResource("https://gateway.invalid/admin", d); err != nil {
			t.Fatal(err)
		}
		if _, err := c.Compile("https://gateway.invalid/admin#/components/schemas/" + name); err != nil {
			t.Fatal(err)
		}
	}
}
func TestM2ResponseDTOsAndRedaction(t *testing.T) {
	d := contract(t)
	for name, value := range map[string]any{"Tenant": tenant.Tenant{}, "Project": tenant.Project{}, "Key": identity.Key{}, "Provider": catalog.Provider{}, "Credential": catalog.CredentialReference{}, "Model": catalog.Model{}, "ModelVersion": catalog.ModelVersion{}, "Endpoint": catalog.Endpoint{}, "Pricing": catalog.Pricing{}, "Policy": governance.Policy{}, "PolicyVersion": governance.Version{}, "Alias": governance.Alias{}, "AuditEvent": db.ListAuditEventsRow{}} {
		t.Run(name, func(t *testing.T) { validate(t, d, name, value) })
	}
	for _, value := range []any{catalog.Endpoint{BaseURL: "sensitive-url", CredentialID: "sensitive-credential", PolicyID: "sensitive-policy"}, catalog.CredentialReference{Reference: "sensitive-reference"}, catalog.ModelVersion{UpstreamModel: "sensitive-upstream"}} {
		b, err := json.Marshal(value)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "sensitive-") {
			t.Fatalf("sensitive metadata disclosed: %T", value)
		}
	}
}
