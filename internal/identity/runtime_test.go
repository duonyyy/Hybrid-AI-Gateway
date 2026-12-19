//go:build integration

package identity

import (
	"bytes"
	"context"
	"hybrid-ai-gateway/internal/tenant"
	"net"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestGatewayIdentityRuntime(t *testing.T) {
	f := newPGFixture(t)
	_, root := f.principal(t)
	a, err := f.auth.Authenticate(context.Background(), root.Reveal())
	if err != nil {
		t.Fatal(err)
	}
	_, limited, err := f.keys.Issue(context.Background(), a, IssueRequest{Scopes: []string{tenant.ScopeRead}})
	if err != nil {
		t.Fatal(err)
	}
	goBin := os.Getenv("GO")
	if goBin == "" {
		goBin = "go"
	}
	binary := t.TempDir() + "/gateway.exe"
	build := exec.Command(goBin, "build", "-buildvcs=false", "-o", binary, "./cmd/gateway")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatal("gateway build", err, string(out))
	}
	freePort := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		address := l.Addr().String()
		_ = l.Close()
		return address
	}
	public, management := freePort(), freePort()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	command := exec.CommandContext(ctx, binary)
	command.Env = append(os.Environ(),
		"GATEWAY_MODE=fixture", "GATEWAY_ADDR="+public, "GATEWAY_MANAGEMENT_ADDR="+management,
		"GATEWAY_IDENTITY_DATABASE_URL="+f.appDSN, "GATEWAY_IDENTITY_LOCAL_ADMIN=true")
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
			t.Error("runtime logged credential")
		}
	})
	client := &http.Client{Timeout: time.Second}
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
		t.Fatal("identity runtime did not become ready")
	}
	check := func(method, address, path, body, token string, want int) {
		request, err := http.NewRequest(method, "http://"+address+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		if token != "" {
			request.Header.Set("Authorization", "Bearer "+token)
		}
		response, err := client.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		if response.StatusCode != want {
			t.Fatal("runtime status", path, response.StatusCode, "want", want)
		}
	}
	check("GET", management, "/admin/v1/tenant", "", "", 401)
	check("GET", management, "/admin/v1/tenant", "", root.Reveal(), 200)
	check("POST", management, "/admin/v1/projects", `{"name":"Runtime project"}`, root.Reveal(), 201)
	check("POST", public, "/v1/chat/completions", `{"model":"fixture-chat","messages":[{"role":"user","content":"test"}]}`, "", 401)
	check("POST", public, "/v1/chat/completions", `{"model":"fixture-chat","messages":[{"role":"user","content":"test"}]}`, limited.Reveal(), 403)
	// Inspect the shared composition root: admin routes exist only on management.
	check("GET", public, "/admin/v1/tenant", "", root.Reveal(), 404)
}
