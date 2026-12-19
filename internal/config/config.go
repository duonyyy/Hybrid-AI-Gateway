// Package config defines the isolated development runtime configuration.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"time"
)

const (
	DefaultMaxBodyBytes    int64 = 1 << 20
	minMaxBodyBytes        int64 = 1024
	maxMaxBodyBytes        int64 = 10 << 20
	DefaultShutdownTimeout       = 10 * time.Second
	minShutdownTimeout           = 100 * time.Millisecond
	maxShutdownTimeout           = 60 * time.Second
)

type Config struct {
	Mode                string
	PublicAddress       string
	ManagementAddress   string
	ShutdownTimeout     time.Duration
	MaxBodyBytes        int64
	IdentityDatabaseURL string
	IdentityLocalAdmin  bool
	CatalogPolicyFile   string
	CacheURL            string
}

func Load() (Config, error) {
	c := Config{
		Mode:              value("GATEWAY_MODE", "disabled"),
		PublicAddress:     value("GATEWAY_ADDR", "127.0.0.1:8080"),
		ManagementAddress: value("GATEWAY_MANAGEMENT_ADDR", "127.0.0.1:8081"),
		ShutdownTimeout:   DefaultShutdownTimeout,
		MaxBodyBytes:      DefaultMaxBodyBytes,
	}
	if raw := os.Getenv("GATEWAY_SHUTDOWN_TIMEOUT"); raw != "" {
		d, err := time.ParseDuration(raw)
		if err != nil || d < minShutdownTimeout || d > maxShutdownTimeout {
			return c, fmt.Errorf("GATEWAY_SHUTDOWN_TIMEOUT must be between %s and %s", minShutdownTimeout, maxShutdownTimeout)
		}
		c.ShutdownTimeout = d
	}
	if raw := os.Getenv("GATEWAY_MAX_BODY_BYTES"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < minMaxBodyBytes || n > maxMaxBodyBytes {
			return c, fmt.Errorf("GATEWAY_MAX_BODY_BYTES must be between %d and %d", minMaxBodyBytes, maxMaxBodyBytes)
		}
		c.MaxBodyBytes = n
	}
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
	c.CacheURL = os.Getenv("GATEWAY_VALKEY_URL")
	if c.CacheURL == "" {
		c.CacheURL = os.Getenv("GATEWAY_REDIS_URL")
	}
	if c.CacheURL != "" {
		if err := validateCacheURL(c.CacheURL); err != nil {
			return c, err
		}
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

func validateCacheURL(raw string) error {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "redis" && u.Scheme != "rediss") || u.Host == "" {
		return fmt.Errorf("invalid cache URL")
	}
	host := u.Hostname()
	port := u.Port()
	if host == "" {
		return fmt.Errorf("invalid cache URL host")
	}
	if port != "" {
		number, err := strconv.Atoi(port)
		if err != nil || number < 1 || number > 65535 {
			return fmt.Errorf("invalid cache URL port")
		}
	}
	return nil
}

func value(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}
