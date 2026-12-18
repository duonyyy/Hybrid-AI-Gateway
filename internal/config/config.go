// Package config defines the isolated development runtime configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Mode                string
	PublicAddress       string
	ManagementAddress   string
	ShutdownTimeout     time.Duration
	IdentityDatabaseURL string
	IdentityLocalAdmin  bool
	CatalogPolicyFile   string
}

func Load() (Config, error) {
	c := Config{Mode: value("GATEWAY_MODE", "disabled"), PublicAddress: value("GATEWAY_ADDR", "127.0.0.1:8080"), ManagementAddress: value("GATEWAY_MANAGEMENT_ADDR", "127.0.0.1:8081"), ShutdownTimeout: 10 * time.Second}
	c.IdentityDatabaseURL = os.Getenv("GATEWAY_IDENTITY_DATABASE_URL")
	c.CatalogPolicyFile = os.Getenv("GATEWAY_CATALOG_POLICY_FILE")
	if c.CatalogPolicyFile != "" && c.IdentityDatabaseURL == "" {
		return c, fmt.Errorf("catalog policy requires identity database")
	}
	local := os.Getenv("GATEWAY_IDENTITY_LOCAL_ADMIN")
	if local != "" && local != "true" && local != "false" {
		return c, fmt.Errorf("GATEWAY_IDENTITY_LOCAL_ADMIN must be true or false")
	}
	c.IdentityLocalAdmin = local == "true"
	if c.IdentityLocalAdmin && (c.Mode != "fixture" || c.IdentityDatabaseURL == "") {
		return c, fmt.Errorf("local identity admin requires fixture mode and identity database")
	}
	if c.Mode != "disabled" && c.Mode != "fixture" {
		return c, fmt.Errorf("GATEWAY_MODE must be disabled or fixture")
	}
	for _, address := range []string{c.PublicAddress, c.ManagementAddress} {
		host, port, err := net.SplitHostPort(address)
		if err != nil || net.ParseIP(host) == nil {
			return c, fmt.Errorf("listener must use an explicit IP and port")
		}
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return c, fmt.Errorf("invalid listener port")
		}
	}
	if c.PublicAddress == c.ManagementAddress {
		return c, fmt.Errorf("public and management addresses must differ")
	}
	return c, nil
}

func value(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
