// FILE SPECIFICATION — L2 STANDARD
// Path: internal/catalog/endpoint_security.go
// Milestone: M2
// Owner: M2-T02
//
// Purpose / responsibilities:
// Validate registered endpoint destinations, DNS/IP, redirects and TLS identity.
//
// Boundaries / invariants:
// Allow explicitly approved private endpoints only; prevent rebinding and unapproved egress.
//
// Dependency boundary:
// Scoped identity, persistence and normalized capabilities; no routing execution.
//
// Verification expectations:
// Test redirects, DNS rebinding and private address cases.
//
// Task requirement context: GW-M2-T02-R01, GW-M2-T02-R02
// Task prerequisites: M1-T01, M2-T01
// References: tasks/M2-REGISTRY-GOVERNANCE/M2-T02-MODEL-CATALOG/TASK.md, docs/DOMAIN_MODEL.md, docs/DATA_CONTRACTS.md, docs/SECURITY_MODEL.md
// Status authority: TRACEABILITY_MATRIX.json; specification only, not implementation evidence.

package catalog

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"hybrid-ai-gateway/internal/tenant"
)

var ErrEndpointDenied = errors.New("endpoint security policy denied destination")

type DNSResolver interface {
	LookupNetIP(context.Context, string, string) ([]netip.Addr, error)
}

// EgressPolicy is an independent deployment/application policy boundary. A nil
// implementation never grants access. Network enforcement remains mandatory.
type EgressPolicy interface {
	Authorize(context.Context, string, netip.AddrPort) error
}
type EgressFunc func(context.Context, string, netip.AddrPort) error

func (f EgressFunc) Authorize(c context.Context, t string, a netip.AddrPort) error { return f(c, t, a) }

// Rule is supplied by trusted operator configuration, never a tenant HTTP body.
// Each rule binds one tenant, provider kind and exact canonical base URL.
type Rule struct {
	ID              string         `json:"id"`
	TenantID        string         `json:"tenant_id"`
	Kind            Kind           `json:"kind"`
	BaseURL         string         `json:"base_url"`
	Local           bool           `json:"local"`
	PrivateNetworks []netip.Prefix `json:"private_networks"`
	AllowLoopback   bool           `json:"allow_loopback"`
}
type Security struct {
	rules    map[string]Rule
	resolver DNSResolver
	egress   EgressPolicy
	roots    *x509.CertPool
}

func NewSecurity(rules []Rule, resolver DNSResolver, egress EgressPolicy, roots *x509.CertPool) (*Security, error) {
	if len(rules) > 256 || egress == nil {
		return nil, ErrEndpointDenied
	}
	if resolver == nil {
		resolver = net.DefaultResolver
	}
	s := &Security{rules: make(map[string]Rule, len(rules)), resolver: resolver, egress: egress}
	if roots != nil {
		s.roots = roots.Clone()
	}
	for _, r := range rules {
		u, err := canonicalURL(r.BaseURL)
		if err != nil || !tenant.ValidID(r.TenantID) || !r.Kind.Valid() || !identifier(r.ID) || len(r.PrivateNetworks) > 32 {
			return nil, ErrEndpointDenied
		}
		if _, exists := s.rules[r.ID]; exists {
			return nil, ErrEndpointDenied
		}
		if !r.Local && (u.Scheme != "https" || len(r.PrivateNetworks) != 0 || r.AllowLoopback) {
			return nil, ErrEndpointDenied
		}
		if r.Local && (r.Kind.Cloud() || len(r.PrivateNetworks) == 0) {
			return nil, ErrEndpointDenied
		}
		for _, p := range r.PrivateNetworks {
			a := p.Addr().Unmap()
			if !p.IsValid() || p != p.Masked() || a.Zone() != "" || (!a.IsPrivate() && !a.IsLoopback()) || p.Addr().Is4In6() {
				return nil, ErrEndpointDenied
			}
			// Check containment of the WHOLE prefix, not just its first IP.
			if a.IsPrivate() && !privatePrefix(p) {
				return nil, ErrEndpointDenied
			}
			if a.IsLoopback() && (!r.AllowLoopback || p.Bits() != a.BitLen()) {
				return nil, ErrEndpointDenied
			}
		}
		r.BaseURL = u.String()
		r.PrivateNetworks = slices.Clone(r.PrivateNetworks)
		s.rules[r.ID] = r
	}
	return s, nil
}
func privatePrefix(p netip.Prefix) bool {
	for _, raw := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"} {
		root := netip.MustParsePrefix(raw)
		if p.Addr().BitLen() == root.Addr().BitLen() && p.Bits() >= root.Bits() && root.Contains(p.Addr()) {
			return true
		}
	}
	return false
}
func identifier(s string) bool { return regexp.MustCompile(`^[A-Za-z0-9_-]{1,100}$`).MatchString(s) }

func canonicalURL(raw string) (*url.URL, error) {
	if len(raw) == 0 || len(raw) > 2048 || strings.ContainsAny(raw, "\\\r\n\t ") {
		return nil, ErrEndpointDenied
	}
	u, err := url.Parse(raw)
	if err != nil || !u.IsAbs() || u.Opaque != "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.RawPath != "" || strings.HasSuffix(u.Host, ":") {
		return nil, ErrEndpointDenied
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, ErrEndpointDenied
	}
	host := strings.ToLower(u.Hostname())
	if host == "" || strings.HasSuffix(host, ".") {
		return nil, ErrEndpointDenied
	}
	if a, err := netip.ParseAddr(host); err == nil {
		if a.Zone() != "" {
			return nil, ErrEndpointDenied
		}
		host = a.Unmap().String()
	} else {
		if len(host) > 253 {
			return nil, ErrEndpointDenied
		}
		for _, label := range strings.Split(host, ".") {
			if !regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`).MatchString(label) {
				return nil, ErrEndpointDenied
			}
		}
	}
	port := u.Port()
	if port == "" {
		port = "443"
		if u.Scheme == "http" {
			port = "80"
		}
	}
	number, err := strconv.ParseUint(port, 10, 16)
	if err != nil || number == 0 {
		return nil, ErrEndpointDenied
	}
	u.Host = net.JoinHostPort(host, strconv.FormatUint(number, 10))
	u.Path = strings.TrimRight(u.Path, "/")
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." {
			return nil, ErrEndpointDenied
		}
	}
	return u, nil
}

type EndpointGuard struct {
	rule     Rule
	base     *url.URL
	security *Security
}

func (s *Security) Bind(tid string, kind Kind, policyID, baseURL string) (*EndpointGuard, error) {
	r, ok := s.rules[policyID]
	if !ok || r.TenantID != tid || r.Kind != kind {
		return nil, ErrEndpointDenied
	}
	u, err := canonicalURL(baseURL)
	if err != nil || r.BaseURL != u.String() {
		return nil, ErrEndpointDenied
	}
	return &EndpointGuard{r, u, s}, nil
}
func (s *Security) ValidateRegistration(ctx context.Context, tid string, kind Kind, policyID, baseURL string) (string, error) {
	g, err := s.Bind(tid, kind, policyID, baseURL)
	if err != nil {
		return "", err
	}
	if _, err = g.addresses(ctx); err != nil {
		return "", ErrEndpointDenied
	}
	return g.base.String(), nil
}
func (g *EndpointGuard) ValidateURL(u *url.URL) error {
	if u == nil || u.User != nil || u.Opaque != "" || u.Fragment != "" || u.Scheme != g.base.Scheme || u.Host != g.base.Host {
		return ErrEndpointDenied
	}
	if u.RawQuery != "" && !(g.rule.Kind == Gemini && u.RawQuery == "alt=sse") {
		return ErrEndpointDenied
	}
	if u.Path != g.base.Path && !strings.HasPrefix(u.Path, g.base.Path+"/") {
		return ErrEndpointDenied
	}
	for _, segment := range strings.Split(u.Path, "/") {
		if segment == "." || segment == ".." || strings.Contains(segment, "\\") {
			return ErrEndpointDenied
		}
	}
	return nil
}
func (g *EndpointGuard) TLSConfig() *tls.Config {
	var roots *x509.CertPool
	if g.security.roots != nil {
		roots = g.security.roots.Clone()
	}
	return &tls.Config{MinVersion: tls.VersionTLS12, ServerName: g.base.Hostname(), RootCAs: roots, NextProtos: []string{"http/1.1"}}
}

func (g *EndpointGuard) addresses(ctx context.Context) ([]netip.Addr, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	var ips []netip.Addr
	if ip, err := netip.ParseAddr(g.base.Hostname()); err == nil {
		ips = []netip.Addr{ip}
	} else {
		ips, err = g.security.resolver.LookupNetIP(ctx, "ip", g.base.Hostname())
		if err != nil {
			return nil, ErrEndpointDenied
		}
	}
	if len(ips) == 0 || len(ips) > 32 {
		return nil, ErrEndpointDenied
	}
	port, _ := strconv.ParseUint(g.base.Port(), 10, 16)
	normalized := make([]netip.Addr, 0, len(ips))
	for _, original := range ips {
		if !original.IsValid() || original.Zone() != "" {
			return nil, ErrEndpointDenied
		}
		ip := original.Unmap()
		if prohibited(ip) {
			return nil, ErrEndpointDenied
		}
		if g.rule.Local {
			if !ip.IsPrivate() && !ip.IsLoopback() {
				return nil, ErrEndpointDenied
			}
			approved := false
			for _, p := range g.rule.PrivateNetworks {
				if p.Contains(ip) {
					approved = true
					break
				}
			}
			if !approved || ip.IsLoopback() && !g.rule.AllowLoopback {
				return nil, ErrEndpointDenied
			}
		} else if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
			return nil, ErrEndpointDenied
		}
		if err := g.security.egress.Authorize(ctx, g.rule.TenantID, netip.AddrPortFrom(ip, uint16(port))); err != nil {
			return nil, ErrEndpointDenied
		}
		if !slices.Contains(normalized, ip) {
			normalized = append(normalized, ip)
		}
	}
	return normalized, nil
}

func prohibited(ip netip.Addr) bool {
	if !ip.IsValid() || ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() {
		return true
	}
	if ip == netip.IPv6Loopback() {
		return false
	}
	// Special-purpose, metadata and transition ranges are denied even for an
	// operator-approved private endpoint. IPv4-mapped IPv6 is normalized first.
	for _, raw := range []string{"0.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "168.63.129.16/32", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4", "::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "fd00:ec2::254/128", "fd20:ce::254/128"} {
		if netip.MustParsePrefix(raw).Contains(ip) {
			return true
		}
	}
	return false
}

func (g *EndpointGuard) DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	if network != "tcp" || address != g.base.Host {
		return nil, ErrEndpointDenied
	}
	ips, err := g.addresses(ctx)
	if err != nil {
		return nil, ErrEndpointDenied
	}
	// One approved address is attempted; no resolver or HTTP-layer fallback.
	selected := net.JoinHostPort(ips[0].String(), g.base.Port())
	conn, err := (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext(ctx, "tcp", selected)
	if err != nil {
		return nil, ErrEndpointDenied
	}
	peer, err := netip.ParseAddrPort(conn.RemoteAddr().String())
	if err != nil || peer.Addr().Unmap() != ips[0] || strconv.Itoa(int(peer.Port())) != g.base.Port() {
		_ = conn.Close()
		return nil, ErrEndpointDenied
	}
	return conn, nil
}
