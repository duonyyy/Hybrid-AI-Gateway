package config

import (
	"testing"
	"time"
)

func clearGatewayEnv(t *testing.T) {
	t.Helper()
	for _, key := range []string{
		"GATEWAY_MODE",
		"GATEWAY_ADDR",
		"GATEWAY_MANAGEMENT_ADDR",
		"GATEWAY_SHUTDOWN_TIMEOUT",
		"GATEWAY_MAX_BODY_BYTES",
		"GATEWAY_IDENTITY_DATABASE_URL",
		"GATEWAY_IDENTITY_LOCAL_ADMIN",
		"GATEWAY_CATALOG_POLICY_FILE",
		"GATEWAY_VALKEY_URL",
		"GATEWAY_REDIS_URL",
	} {
		t.Setenv(key, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearGatewayEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.Mode != "disabled" {
		t.Fatalf("expected default mode disabled, got %q", cfg.Mode)
	}
	if cfg.PublicAddress != "127.0.0.1:8080" || cfg.ManagementAddress != "127.0.0.1:8081" {
		t.Fatalf("unexpected default listeners: public=%q management=%q", cfg.PublicAddress, cfg.ManagementAddress)
	}
	if cfg.ShutdownTimeout != DefaultShutdownTimeout {
		t.Fatalf("expected default shutdown timeout %s, got %s", DefaultShutdownTimeout, cfg.ShutdownTimeout)
	}
	if cfg.MaxBodyBytes != DefaultMaxBodyBytes {
		t.Fatalf("expected default max body bytes %d, got %d", DefaultMaxBodyBytes, cfg.MaxBodyBytes)
	}
}

func TestLoadValidOverrides(t *testing.T) {
	clearGatewayEnv(t)
	t.Setenv("GATEWAY_MODE", "fixture")
	t.Setenv("GATEWAY_ADDR", "0.0.0.0:9080")
	t.Setenv("GATEWAY_MANAGEMENT_ADDR", "127.0.0.1:9090")
	t.Setenv("GATEWAY_SHUTDOWN_TIMEOUT", "5s")
	t.Setenv("GATEWAY_MAX_BODY_BYTES", "65536")
	t.Setenv("GATEWAY_VALKEY_URL", "rediss://127.0.0.1:6379/0")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.Mode != "fixture" || cfg.ShutdownTimeout != 5*time.Second || cfg.MaxBodyBytes != 65536 {
		t.Fatalf("unexpected config values: %+v", cfg)
	}
	if cfg.CacheURL != "rediss://127.0.0.1:6379/0" {
		t.Fatalf("unexpected CacheURL: %q", cfg.CacheURL)
	}
}

func TestLoadRejectsInvalidConfigurations(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "cannot activate production mode",
			env:  map[string]string{"GATEWAY_MODE": "production"},
		},
		{
			name: "hostname listener rejected",
			env:  map[string]string{"GATEWAY_ADDR": "localhost:8080"},
		},
		{
			name: "port zero rejected",
			env:  map[string]string{"GATEWAY_ADDR": "127.0.0.1:0"},
		},
		{
			name: "port overflow rejected",
			env:  map[string]string{"GATEWAY_MANAGEMENT_ADDR": "127.0.0.1:70000"},
		},
		{
			name: "colliding public and management listeners",
			env:  map[string]string{"GATEWAY_ADDR": "127.0.0.1:8080", "GATEWAY_MANAGEMENT_ADDR": "127.0.0.1:8080"},
		},
		{
			name: "catalog policy without identity database",
			env:  map[string]string{"GATEWAY_CATALOG_POLICY_FILE": "/etc/policy.json"},
		},
		{
			name: "invalid local admin flag",
			env:  map[string]string{"GATEWAY_IDENTITY_LOCAL_ADMIN": "yes"},
		},
		{
			name: "local admin without fixture mode",
			env:  map[string]string{"GATEWAY_IDENTITY_LOCAL_ADMIN": "true", "GATEWAY_IDENTITY_DATABASE_URL": "postgres://127.0.0.1:5432/db"},
		},
		{
			name: "invalid cache scheme",
			env:  map[string]string{"GATEWAY_VALKEY_URL": "http://127.0.0.1:6379"},
		},
		{
			name: "invalid cache port",
			env:  map[string]string{"GATEWAY_REDIS_URL": "redis://127.0.0.1:99999"},
		},
		{
			name: "shutdown timeout below minimum",
			env:  map[string]string{"GATEWAY_SHUTDOWN_TIMEOUT": "10ms"},
		},
		{
			name: "shutdown timeout above maximum",
			env:  map[string]string{"GATEWAY_SHUTDOWN_TIMEOUT": "5m"},
		},
		{
			name: "max body bytes below minimum",
			env:  map[string]string{"GATEWAY_MAX_BODY_BYTES": "100"},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearGatewayEnv(t)
			for k, v := range tc.env {
				t.Setenv(k, v)
			}
			if _, err := Load(); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
