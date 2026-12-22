//go:build integration

package integration

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TestREADMEQuickstart runs every documented CLI on a newly created database.
// Bootstrap stdout is captured only in memory; credentials never enter test logs.
func TestREADMEQuickstart(t *testing.T) {
	dsn := os.Getenv("M2_TEST_ADMIN_DSN")
	if dsn == "" {
		t.Fatal("isolated M2_TEST_ADMIN_DSN required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal("admin pool failed")
	}
	defer admin.Close()
	suffix := strings.ReplaceAll(newUUID(t), "-", "")[:12]
	dbName := "quickstart_" + suffix
	appRole := "qs_app_" + suffix
	bootstrapRole := "qs_bootstrap_" + suffix
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatal("create isolated database failed")
	}
	defer func() {
		clean, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(clean, "DROP DATABASE "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error("database cleanup failed")
		}
		for _, role := range []string{appRole, bootstrapRole} {
			if _, err := admin.Exec(clean, "DROP ROLE IF EXISTS "+pgx.Identifier{role}.Sanitize()); err != nil {
				t.Error("role cleanup failed")
			}
		}
	}()
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid isolated DSN")
	}
	u.Path = "/" + dbName
	operatorDSN := u.String()
	binDir := t.TempDir()
	bins := map[string]string{}
	for _, name := range []string{"migrate", "identity-bootstrap", "gateway", "healthcheck"} {
		binary := filepath.Join(binDir, name+".exe")
		cmd := exec.CommandContext(ctx, "go", "build", "-buildvcs=false", "-o", binary, "./cmd/"+name)
		cmd.Dir = "../.."
		if _, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build %s failed: %v", name, err)
		}
		bins[name] = binary
	}
	command := func(name string, env []string, args ...string) []byte {
		t.Helper()
		cmd := exec.CommandContext(ctx, bins[name], args...)
		cmd.Env = append(os.Environ(), env...)
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("CLI %s failed (output redacted): %v", name, err)
		}
		return out
	}
	command("migrate", []string{"GATEWAY_MIGRATION_DATABASE_URL=" + operatorDSN}, "up")
	for _, r := range []struct{ login, group string }{{appRole, "hgw_app"}, {bootstrapRole, "hgw_identity_bootstrap"}} {
		if _, err := admin.Exec(ctx, "CREATE ROLE "+pgx.Identifier{r.login}.Sanitize()+" LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEDB NOCREATEROLE NOREPLICATION"); err != nil {
			t.Fatal("create login failed")
		}
		if _, err := admin.Exec(ctx, "GRANT "+pgx.Identifier{r.group}.Sanitize()+" TO "+pgx.Identifier{r.login}.Sanitize()); err != nil {
			t.Fatal("grant restricted role failed")
		}
	}
	u.User = url.User(bootstrapRole)
	var issued struct {
		TenantID, KeyID string
		Secret          string `json:"secret"`
	}
	if err = json.Unmarshal(command("identity-bootstrap", []string{"GATEWAY_BOOTSTRAP_DATABASE_URL=" + u.String()}, "Quickstart tenant"), &issued); err != nil || issued.Secret == "" {
		t.Fatal("bootstrap returned invalid issuance")
	}
	free := func() string {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		addr := l.Addr().String()
		_ = l.Close()
		return addr
	}
	pub, mgmt := free(), free()
	u.User = url.User(appRole)
	runCtx, stop := context.WithCancel(ctx)
	var logs bytes.Buffer
	cmd := exec.CommandContext(runCtx, bins["gateway"])
	cmd.Env = append(os.Environ(), "GATEWAY_MODE=disabled", "GATEWAY_ADDR="+pub, "GATEWAY_MANAGEMENT_ADDR="+mgmt, "GATEWAY_IDENTITY_DATABASE_URL="+u.String(), "GATEWAY_CATALOG_POLICY_FILE=", "GATEWAY_IDENTITY_LOCAL_ADMIN=false", "GATEWAY_VALKEY_URL=", "GATEWAY_REDIS_URL=")
	cmd.Stdout = &logs
	cmd.Stderr = &logs
	if err = cmd.Start(); err != nil {
		stop()
		t.Fatal("start failed")
	}
	defer func() {
		stop()
		_ = cmd.Wait()
		if strings.Contains(logs.String(), issued.Secret) {
			t.Error("credential leaked in process log")
		}
	}()
	client := &http.Client{Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	ready := false
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		res, err := client.Get("http://" + mgmt + "/readyz")
		if err == nil {
			_ = res.Body.Close()
			if res.StatusCode == 200 {
				ready = true
				break
			}
		}
		time.Sleep(25 * time.Millisecond)
	}
	if !ready {
		t.Fatal("gateway not ready")
	}
	command("healthcheck", []string{"GATEWAY_HEALTHCHECK_URL=http://" + mgmt + "/readyz"})
	call := func(method, addr, path, body string, want int) map[string]any {
		t.Helper()
		req, err := http.NewRequestWithContext(ctx, method, "http://"+addr+path, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer "+issued.Secret)
		res, err := client.Do(req)
		if err != nil {
			t.Fatal("HTTP failed")
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(res.Body, 32768))
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != want {
			t.Fatalf("%s %s: status %d want %d (body redacted)", method, path, res.StatusCode, want)
		}
		var value map[string]any
		_ = json.Unmarshal(raw, &value)
		return value
	}
	if got := call("GET", mgmt, "/admin/v1/tenant", "", 200); got["name"] != "Quickstart tenant" {
		t.Fatal("bootstrap readback mismatch")
	}
	project := call("POST", mgmt, "/admin/v1/projects", `{"name":"CLI project"}`, 201)
	if project["name"] != "CLI project" {
		t.Fatal("mutation readback mismatch")
	}
	call("GET", mgmt, "/admin/v1/projects", "", 200)
	audit := call("GET", mgmt, "/admin/v1/audit", "", 200)
	events, ok := audit["data"].([]any)
	if !ok || len(events) == 0 {
		t.Fatal("durable audit missing")
	}
	call("GET", pub, "/admin/v1/tenant", "", 404)
	call("POST", pub, "/v1/chat/completions", `{"model":"fixture","messages":[{"role":"user","content":"fixture"}]}`, 503)
	t.Log(fmt.Sprintf("CLI migration/bootstrap/healthcheck/gateway + tenant/project/audit readback and disabled inference verified on new DB (%d audit rows)", len(events)))
}
