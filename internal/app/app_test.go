// M1 integration: exercise the actual composition root using isolated loopback HTTP.
// Synthetic inference verifies wiring only; no external provider or billable dispatch.
package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/config"
)

func TestRuntimeFixtureAndDisabled(t *testing.T) {
	for _, mode := range []string{"fixture", "disabled"} {
		t.Run(mode, func(t *testing.T) {
			// Hold both ephemeral ports until allocated to avoid selecting the same port.
			public, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer public.Close()
			management, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer management.Close()
			cfg := config.Config{Mode: mode, PublicAddress: public.Addr().String(), ManagementAddress: management.Addr().String(), MaxBodyBytes: config.DefaultMaxBodyBytes, ShutdownTimeout: time.Second}
			_ = public.Close()
			_ = management.Close()
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- Run(ctx, cfg, slog.New(slog.NewTextHandler(io.Discard, nil))) }()
			t.Cleanup(func() {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("runtime shutdown: %v", err)
					}
				case <-time.After(3 * time.Second):
					t.Error("runtime failed to stop")
				}
			})
			client := &http.Client{Timeout: 2 * time.Second}
			defer client.CloseIdleConnections()
			managementURL := "http://" + cfg.ManagementAddress
			publicURL := "http://" + cfg.PublicAddress
			ready := false
			deadline := time.Now().Add(5 * time.Second)
			for time.Now().Before(deadline) {
				response, err := client.Get(managementURL + "/readyz")
				if err == nil {
					_, _ = io.Copy(io.Discard, response.Body)
					_ = response.Body.Close()
					if response.StatusCode == 200 {
						ready = true
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
			}
			if !ready {
				t.Fatal("runtime never ready")
			}
			call := func(base, path, body string) (int, string) {
				t.Helper()
				var response *http.Response
				var err error
				if body == "" {
					response, err = client.Get(base + path)
				} else {
					response, err = client.Post(base+path, "application/json", strings.NewReader(body))
				}
				if err != nil {
					t.Fatal(err)
				}
				defer response.Body.Close()
				data, err := io.ReadAll(response.Body)
				if err != nil {
					t.Fatal(err)
				}
				return response.StatusCode, string(data)
			}
			if status, body := call(managementURL, "/healthz", ""); status != 200 || !strings.Contains(body, `"production_dispatch":false`) {
				t.Fatalf("health: %d %s", status, body)
			}
			if status, body := call(managementURL, "/metrics", ""); status != 200 || !strings.Contains(body, "gateway_production_dispatch_enabled 0") {
				t.Fatalf("metrics: %d", status)
			}
			for _, path := range []string{"/healthz", "/readyz", "/metrics"} {
				if status, _ := call(publicURL, path, ""); status != 404 {
					t.Fatalf("management route exposed publicly: %s status=%d", path, status)
				}
			}
			for _, streaming := range []bool{false, true} {
				request := `{"model":"fixture","messages":[{"role":"user","content":"fixture"}]}`
				if streaming {
					request = strings.TrimSuffix(request, "}") + `,"stream":true}`
				}
				status, body := call(publicURL, "/v1/chat/completions", request)
				if mode == "disabled" {
					if status != 503 || !strings.Contains(body, "inference_disabled") {
						t.Fatalf("disabled gate: %d %s", status, body)
					}
				} else if status != 200 || !strings.Contains(body, "Local fixture response.") || streaming && strings.Count(body, "[DONE]") != 1 || !streaming && !strings.Contains(body, `"usage":null`) {
					t.Fatalf("fixture: %d %s", status, body)
				}
			}
			status, body := call(publicURL, "/v1/embeddings", `{"model":"fixture","input":"abc"}`)
			if mode == "fixture" {
				var result struct {
					Data []struct {
						Vector []float64 `json:"embedding"`
					} `json:"data"`
				}
				if status != 200 || json.Unmarshal([]byte(body), &result) != nil || len(result.Data) != 1 || len(result.Data[0].Vector) != 2 || result.Data[0].Vector[0] != 3 {
					t.Fatalf("synthetic embedding: %d %s", status, body)
				}
			} else if status != 503 {
				t.Fatalf("disabled embeddings: %d", status)
			}
		})
	}
}
