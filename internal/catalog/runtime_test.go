//go:build integration

package catalog

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestCatalogGatewayRuntime(t *testing.T) {
	f := newCatalogFixture(t)
	a, root := f.principal(t)
	goBin := os.Getenv("GO")
	if goBin == "" {
		goBin = "go"
	}
	work := t.TempDir()
	binary := work + "/gateway.exe"
	build := exec.Command(goBin, "build", "-buildvcs=false", "-o", binary, "./cmd/gateway")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal("gateway build", err, string(out))
	}
	free := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := l.Addr().String()
		_ = l.Close()
		return address
	}
	public, management := free(), free()
	policy := `{"rules":[{"id":"runtime","tenant_id":"` + a.TenantID() + `","kind":"vllm","base_url":"http://127.0.0.1:8000/v1","local":true,"private_networks":["127.0.0.1/32"],"allow_loopback":true}],"egress_cidrs":["127.0.0.1/32"]}`
	if err := os.WriteFile(work+"/policy.json", []byte(policy), 0600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Env = append(os.Environ(), "GATEWAY_MODE=fixture", "GATEWAY_ADDR="+public, "GATEWAY_MANAGEMENT_ADDR="+management, "GATEWAY_IDENTITY_DATABASE_URL="+f.appDSN, "GATEWAY_IDENTITY_LOCAL_ADMIN=true", "GATEWAY_CATALOG_POLICY_FILE="+work+"/policy.json")
	var logs bytes.Buffer
	command.Stdout = &logs
	command.Stderr = &logs
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cancel()
		_ = command.Wait()
		if strings.Contains(logs.String(), root.Reveal()) {
			t.Error("runtime credential logging")
		}
	})
	client := &http.Client{Timeout: 2 * time.Second}
	ready := false
	for range 200 {
		response, err := client.Get("http://" + management + "/readyz")
		if err == nil {
			_ = response.Body.Close()
			if response.StatusCode == 200 {
				ready = true
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("catalog runtime not ready")
	}
	call := func(method, path string, body any, want int, isPublic bool) []byte {
		t.Helper()
		var input []byte
		var err error
		if body != nil {
			input, err = json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
		}
		address := management
		if isPublic {
			address = public
		}
		request, err := http.NewRequest(method, "http://"+address+path, bytes.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer "+root.Reveal())
		request.Header.Set("Content-Type", "application/json")
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		data, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != want {
			t.Fatal("runtime status", path, response.StatusCode, want)
		}
		return data
	}
	decodeID := func(data []byte) string {
		var v struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(data, &v) != nil || v.ID == "" {
			t.Fatal("missing persisted identity")
		}
		return v.ID
	}
	providerID := decodeID(call("POST", "/admin/v1/providers", map[string]any{"name": "Runtime provider", "kind": "vllm"}, 201, false))
	modelID := decodeID(call("POST", "/admin/v1/models", map[string]any{"provider_id": providerID, "name": "Runtime model", "capabilities": caps(), "visible": true}, 201, false))
	versionID := decodeID(call("POST", "/admin/v1/model-versions", map[string]any{"model_id": modelID, "version": "v1.0", "upstream_model": "runtime-model", "capabilities": caps(), "usage_reporting": "optional"}, 201, false))
	endpointBody := map[string]any{"version_id": versionID, "base_url": "http://127.0.0.1:8000/v1", "policy_id": "runtime", "region": "local", "capacity_domain": "runtime", "capabilities": caps(), "usage_reporting": "optional"}
	endpointID := decodeID(call("POST", "/admin/v1/endpoints", endpointBody, 201, false))
	endpointBody["base_url"] = "http://169.254.169.254/latest/meta-data"
	call("POST", "/admin/v1/endpoints", endpointBody, 403, false)
	priceID := decodeID(call("POST", "/admin/v1/model-pricing", map[string]any{"version_id": versionID, "version": 1, "currency": "USD", "unit_tokens": 1000000, "input_micros": 10, "output_micros": 20, "effective_from": time.Now().UTC()}, 201, false))
	if raw := string(call("GET", "/v1/models", nil, 200, true)); strings.Contains(raw, modelID) {
		t.Fatal("unpublished model advertised")
	}
	policyID := decodeID(call("POST", "/admin/v1/policies", map[string]any{"name": "Runtime policy"}, 201, false))
	policySpec := map[string]any{"aliases": []string{"runtime-alias"}, "allowed_providers": []string{providerID}, "allowed_models": []string{modelID}, "allowed_endpoints": []string{endpointID}, "candidates": []map[string]string{{"provider_id": providerID, "model_id": modelID, "model_version_id": versionID, "endpoint_id": endpointID, "pricing_id": priceID}}, "local_only": true, "allow_cloud": false, "regions": []string{"local"}, "required_capabilities": caps(), "strategies": []string{"direct"}, "fallback_endpoints": []string{}}
	var versionResult struct {
		Version struct {
			ID string `json:"id"`
		}
	}
	if err := json.Unmarshal(call("POST", "/admin/v1/policies/"+policyID+"/versions", map[string]any{"expected_revision": 1, "spec": policySpec}, 201, false), &versionResult); err != nil {
		t.Fatal(err)
	}
	call("POST", "/admin/v1/policies/"+policyID+"/publish", map[string]any{"expected_revision": 2, "version_id": versionResult.Version.ID}, 200, false)
	call("POST", "/admin/v1/policies/"+policyID+"/publish", map[string]any{"expected_revision": 2, "version_id": versionResult.Version.ID}, 409, false)
	visible := string(call("GET", "/v1/models", nil, 200, true))
	if !strings.Contains(visible, "runtime-alias") || strings.Contains(visible, modelID) || strings.Contains(visible, providerID) || strings.Contains(visible, endpointID) || strings.Contains(visible, "127.0.0.1") || strings.Contains(visible, "secret://") {
		t.Fatal("public policy alias visibility/redaction")
	}
	auditData := string(call("GET", "/admin/v1/audit", nil, 200, false))
	if !strings.Contains(auditData, "policy.publish") || !strings.Contains(auditData, "catalog.provider.create") || strings.Contains(auditData, root.Reveal()) {
		t.Fatal("durable audit runtime integration")
	}
	call("GET", "/admin/v1/providers", nil, 404, true)
	call("PATCH", "/admin/v1/providers/"+providerID+"/state", map[string]any{"revision": 1, "active": false}, 200, false)
	if raw := string(call("GET", "/v1/models", nil, 200, true)); strings.Contains(raw, "runtime-alias") {
		t.Fatal("deactivated provider advertised")
	}
	history := string(call("GET", "/admin/v1/endpoints/"+endpointID+"/history", nil, 200, false))
	if !strings.Contains(history, versionID) || strings.Contains(history, "127.0.0.1") || strings.Contains(history, "base_url") {
		t.Fatal("historical endpoint resolution/redaction")
	}
	call("GET", "/admin/v1/model-pricing/"+priceID, nil, 200, false)
}
