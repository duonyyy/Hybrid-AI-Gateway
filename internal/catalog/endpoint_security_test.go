package catalog

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"hybrid-ai-gateway/internal/inference"
	"hybrid-ai-gateway/internal/provider"
	"hybrid-ai-gateway/internal/provider/compatible"
)

const testTenant = "10000000-0000-4000-8000-000000000001"

type fixedDNS struct {
	addresses []netip.Addr
	poison    atomic.Bool
	calls     atomic.Int64
}

func (d *fixedDNS) LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error) {
	d.calls.Add(1)
	if d.poison.Load() {
		return []netip.Addr{netip.MustParseAddr("169.254.169.254")}, nil
	}
	return append([]netip.Addr(nil), d.addresses...), nil
}
func testSecurity(t *testing.T, rule Rule, dns DNSResolver, roots *x509.CertPool) *Security {
	t.Helper()
	networks := rule.PrivateNetworks
	if !rule.Local {
		networks = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0"), netip.MustParsePrefix("::/0")}
	}
	egress, err := NewCIDREgress(networks)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewSecurity([]Rule{rule}, dns, egress, roots)
	if err != nil {
		t.Fatal(err)
	}
	return s
}
func caps() inference.Capabilities {
	return inference.Capabilities{Chat: true, Streaming: true, Sampling: true, ContextTokens: 8192, MaxOutputTokens: 1024}
}
func request() inference.ChatRequest {
	return inference.ChatRequest{RequestID: "security-fixture", Model: "registered-model", Messages: []inference.Message{{Role: inference.User, Content: []inference.Content{{Type: "text", Text: "test"}}}}, Parameters: inference.GenerationParameters{MaxOutputTokens: 8}, Deadline: time.Now().Add(3 * time.Second)}
}
func TestEndpointURLAndAddressValidation(t *testing.T) {
	ctx := context.Background()
	for _, raw := range []string{"file:///etc/passwd", "https://user:password@example.com", "https://example.com?x=y", "https://example.com#fragment", "https://example.com:0/v1", "https://example.com:65536/v1", "https://example.com./v1", "https://bad_host/v1", "https://example.com/v1/../admin", "https://example.com/%2e%2e/admin", "https://[fe80::1%25eth0]/v1", "https://example.com\\@127.0.0.1", "https://example.com/\n"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := canonicalURL(raw); err == nil {
				t.Fatal("invalid URL accepted")
			}
		})
	}
	dns := &fixedDNS{addresses: []netip.Addr{netip.MustParseAddr("8.8.8.8")}}
	rule := Rule{ID: "cloud", TenantID: testTenant, Kind: OpenAI, BaseURL: "https://approved.example/v1"}
	security := testSecurity(t, rule, dns, nil)
	if _, err := security.ValidateRegistration(ctx, testTenant, OpenAI, rule.ID, rule.BaseURL); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"https://attacker.example/v1", "https://approved.example:8443/v1", "http://approved.example/v1", "https://approved.example/admin"} {
		if _, err := security.Bind(testTenant, OpenAI, rule.ID, raw); err == nil {
			t.Fatal("allowlist escaped")
		}
	}
	for _, ip := range []string{"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.2", "169.254.169.254", "100.100.100.200", "168.63.129.16", "0.0.0.0", "224.0.0.1", "240.0.0.1", "192.0.2.1", "198.18.0.1", "::1", "::", "fe80::1", "ff02::1", "fd00::1", "::ffff:169.254.169.254", "::ffff:127.0.0.1", "64:ff9b::a9fe:a9fe", "2002:7f00:1::", "fd00:ec2::254"} {
		t.Run(ip, func(t *testing.T) {
			dns.addresses = []netip.Addr{netip.MustParseAddr(ip)}
			if _, err := security.ValidateRegistration(ctx, testTenant, OpenAI, rule.ID, rule.BaseURL); err == nil {
				t.Fatal("prohibited address accepted")
			}
		})
	}
	dns.addresses = []netip.Addr{netip.MustParseAddr("8.8.8.8"), netip.MustParseAddr("::ffff:169.254.169.254")}
	if _, err := security.ValidateRegistration(ctx, testTenant, OpenAI, rule.ID, rule.BaseURL); err == nil {
		t.Fatal("mixed DNS answer accepted")
	}
}
func TestExplicitPrivateApprovalsAndEgress(t *testing.T) {
	ctx := context.Background()
	for _, ip := range []string{"10.20.0.1", "fd12::1", "127.0.0.1", "::1"} {
		t.Run(ip, func(t *testing.T) {
			a := netip.MustParseAddr(ip)
			rule := Rule{ID: "local", TenantID: testTenant, Kind: VLLM, BaseURL: "http://" + net.JoinHostPort(ip, "8000") + "/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.PrefixFrom(a, a.BitLen())}, AllowLoopback: a.IsLoopback()}
			security := testSecurity(t, rule, nil, nil)
			if _, err := security.ValidateRegistration(ctx, testTenant, VLLM, rule.ID, rule.BaseURL); err != nil {
				t.Fatal(err)
			}
			denied, err := NewSecurity([]Rule{rule}, nil, EgressFunc(func(context.Context, string, netip.AddrPort) error { return ErrEndpointDenied }), nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = denied.ValidateRegistration(ctx, testTenant, VLLM, rule.ID, rule.BaseURL); err == nil {
				t.Fatal("egress failure ignored")
			}
		})
	}
	rule := Rule{ID: "forbidden-cloud", TenantID: testTenant, Kind: OpenAI, BaseURL: "https://127.0.0.1/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, AllowLoopback: true}
	if _, err := NewSecurity([]Rule{rule}, nil, EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil); err == nil {
		t.Fatal("cloud private approval accepted")
	}
	if _, err := NewSecurity(nil, nil, nil, nil); err == nil {
		t.Fatal("missing egress allowed")
	}
}
func tlsFixture(t *testing.T, handler http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Config.ErrorLog = log.New(io.Discard, "", 0)
	server.StartTLS()
	t.Cleanup(server.Close)
	return server
}
func fixtureClient(t *testing.T, security *Security, rule Rule) *provider.Client {
	t.Helper()
	g, err := security.Bind(testTenant, VLLM, rule.ID, rule.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := compatible.New(provider.Config{BaseURL: g.base.String(), APIKey: "selected-provider-secret", UpstreamModel: "upstream-name", EndpointPolicy: g, Target: inference.Target{Identity: inference.Identity{ProviderID: "p", ModelID: "registered-model", Version: "v", EndpointID: "e"}, ModelCapabilities: caps(), EndpointCapabilities: caps()}, Timeout: 3 * time.Second, MaxResponseBytes: 1 << 20}, compatible.VLLM)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}
func tlsRule(server *httptest.Server, host string) Rule {
	u, _ := url.Parse(server.URL)
	if host != "" {
		u.Host = net.JoinHostPort(host, u.Port())
	}
	u.Path = "/v1"
	return Rule{ID: "tls", TenantID: testTenant, Kind: VLLM, BaseURL: u.String(), Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}, AllowLoopback: true}
}
func TestActualM1TransportTLSRebindingAndNoReuse(t *testing.T) {
	var calls atomic.Int64
	server := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		if r.Header.Get("Authorization") != "Bearer selected-provider-secret" {
			t.Error("wrong credential binding")
		}
		var body struct {
			Model string `json:"model"`
		}
		if json.NewDecoder(r.Body).Decode(&body) != nil || body.Model != "upstream-name" {
			t.Error("registered upstream model was not selected")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"fixture","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	})
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	host := "example.com"
	if len(server.Certificate().DNSNames) > 0 {
		host = server.Certificate().DNSNames[0]
	}
	rule := tlsRule(server, host)
	dns := &fixedDNS{addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	security := testSecurity(t, rule, dns, roots)
	if _, err := security.ValidateRegistration(context.Background(), testTenant, VLLM, rule.ID, rule.BaseURL); err != nil {
		t.Fatal(err)
	}
	client := fixtureClient(t, security, rule)
	response, err := client.Complete(context.Background(), request(), 1)
	if err != nil || response.Target.ModelID != "registered-model" {
		t.Fatal("TLS or identity integration", err)
	}
	dns.poison.Store(true)
	if _, err = client.Complete(context.Background(), request(), 1); err == nil {
		t.Fatal("DNS rebinding/connection reuse bypassed guard")
	}
	if calls.Load() != 1 || dns.calls.Load() < 3 {
		t.Fatal("connection-time DNS validation not exercised")
	}
}
func TestActualTransportRedirectAndTLSFailures(t *testing.T) {
	var victimCalls atomic.Int64
	victim := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) { victimCalls.Add(1); w.WriteHeader(200) })
	for _, location := range []string{victim.URL + "/private", "http://169.254.169.254/latest/meta-data"} {
		t.Run(location, func(t *testing.T) {
			var calls atomic.Int64
			server := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
				calls.Add(1)
				w.Header().Set("Location", location)
				w.WriteHeader(307)
			})
			roots := x509.NewCertPool()
			roots.AddCert(server.Certificate())
			rule := tlsRule(server, "")
			client := fixtureClient(t, testSecurity(t, rule, nil, roots), rule)
			if _, err := client.Complete(context.Background(), request(), 1); err == nil {
				t.Fatal("redirect success")
			}
			if calls.Load() != 1 || victimCalls.Load() != 0 {
				t.Fatal("redirect sent credentials to another destination")
			}
		})
	}
	var calls atomic.Int64
	server := tlsFixture(t, func(http.ResponseWriter, *http.Request) { calls.Add(1) })
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	wrong := tlsRule(server, "wrong.invalid")
	dns := &fixedDNS{addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	client := fixtureClient(t, testSecurity(t, wrong, dns, roots), wrong)
	if _, err := client.Complete(context.Background(), request(), 1); err == nil {
		t.Fatal("hostname verification bypassed")
	}
	correct := tlsRule(server, "")
	untrusted := fixtureClient(t, testSecurity(t, correct, nil, nil), correct)
	if _, err := untrusted.Complete(context.Background(), request(), 1); err == nil {
		t.Fatal("untrusted certificate accepted")
	}
	if calls.Load() != 0 {
		t.Fatal("HTTP credentials sent before TLS verification")
	}
}
func TestCredentialAndInternalMetadataRedaction(t *testing.T) {
	value, err := NewCredential("provider-secret-value")
	if err != nil {
		t.Fatal(err)
	}
	config := provider.Config{APIKey: value.Reveal(), BaseURL: "https://internal-endpoint.example"}
	var logs bytes.Buffer
	slog.New(slog.NewJSONHandler(&logs, nil)).Info("fixture", "credential", value, "config", config)
	raw, _ := json.Marshal(config)
	for _, out := range []string{fmt.Sprint(value), fmt.Sprintf("%#v", value), fmt.Sprintf("%+v", config), string(raw), logs.String()} {
		if strings.Contains(out, value.Reveal()) || strings.Contains(out, config.BaseURL) {
			t.Fatal("credential/config disclosed")
		}
	}
	endpoint := Endpoint{ID: "e", BaseURL: "https://internal.example", CredentialID: "private-id", PolicyID: "private-policy", CapacityDomain: "internal-capacity"}
	raw, _ = json.Marshal(endpoint)
	if strings.Contains(string(raw), endpoint.BaseURL) || strings.Contains(string(raw), endpoint.CredentialID) || strings.Contains(string(raw), endpoint.PolicyID) || strings.Contains(string(raw), endpoint.CapacityDomain) {
		t.Fatal("internal metadata serialized")
	}
	if _, err := NewCredential("bad\nvalue"); err == nil {
		t.Fatal("header injection accepted")
	}
}
func TestCanonicalCapabilitiesAndExactPricing(t *testing.T) {
	c := caps()
	bad := c
	bad.ContextTokens = 0
	if ValidCapabilities(bad) {
		t.Fatal("zero context")
	}
	bad = c
	bad.MaxOutputTokens = c.ContextTokens + 1
	if ValidCapabilities(bad) {
		t.Fatal("invalid token limits")
	}
	smaller := c
	smaller.ContextTokens = 1024
	smaller.MaxOutputTokens = 128
	if !CompatibleCapabilities(c, smaller) {
		t.Fatal("valid subset denied")
	}
	if CompatibleCapabilities(smaller, c) {
		t.Fatal("capability expansion accepted")
	}
	p := Pricing{Version: 1, Currency: "USD", UnitTokens: 1_000_000, InputMicros: 9_007_199_254_740_993, EffectiveFrom: time.Now()}
	if !p.Valid() {
		t.Fatal("exact price denied")
	}
	raw, _ := json.Marshal(p)
	if !strings.Contains(string(raw), "9007199254740993") {
		t.Fatal("float money conversion")
	}
	p.InputMicros = -1
	if p.Valid() {
		t.Fatal("negative pricing accepted")
	}
	if validUpstreamModel("../secret") || validUpstreamModel("m?api_key=secret") {
		t.Fatal("upstream model path injection accepted")
	}
}

func TestProxyEnvironmentCannotBypassPinnedTransport(t *testing.T) {
	var proxyCalls atomic.Int64
	proxy := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { proxyCalls.Add(1); w.WriteHeader(502) }))
	defer proxy.Close()
	t.Setenv("HTTPS_PROXY", proxy.URL)
	t.Setenv("HTTP_PROXY", proxy.URL)
	t.Setenv("ALL_PROXY", proxy.URL)
	t.Setenv("NO_PROXY", "")
	server := tlsFixture(t, func(w http.ResponseWriter, r *http.Request) {
		if r.ProtoMajor != 1 {
			t.Error("HTTP/2 connection reuse enabled")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"proxy","choices":[{"index":0,"message":{"role":"assistant","content":"ok"},"finish_reason":"stop"}]}`))
	})
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	host := "example.com"
	if len(server.Certificate().DNSNames) > 0 {
		host = server.Certificate().DNSNames[0]
	}
	rule := tlsRule(server, host)
	dns := &fixedDNS{addresses: []netip.Addr{netip.MustParseAddr("127.0.0.1")}}
	client := fixtureClient(t, testSecurity(t, rule, dns, roots), rule)
	if _, err := client.Complete(context.Background(), request(), 1); err != nil {
		t.Fatal(err)
	}
	if proxyCalls.Load() != 0 {
		t.Fatal("ambient proxy used")
	}
}
func TestM1RequiresPolicyOutsideIsolatedLoopbackFixture(t *testing.T) {
	config := provider.Config{BaseURL: "https://approved.example/v1", APIKey: "secret", Target: inference.Target{Identity: inference.Identity{ProviderID: "p", ModelID: "m", Version: "v", EndpointID: "e"}, ModelCapabilities: caps(), EndpointCapabilities: caps()}, Timeout: time.Second, MaxResponseBytes: 1024}
	if client, err := compatible.New(config, compatible.VLLM); err == nil {
		client.Close()
		t.Fatal("unguarded nonfixture client accepted")
	}
}

// A prefix whose first address is private can still include public destinations.
func TestLocalApprovalRejectsPublicSupernets(t *testing.T) {
	for _, prefix := range []string{"10.0.0.0/7", "172.16.0.0/11", "192.168.0.0/13"} {
		t.Run(prefix, func(t *testing.T) {
			rule := Rule{ID: "local", TenantID: testTenant, Kind: VLLM, BaseURL: "http://approved.example:8000/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix(prefix)}}
			if _, err := NewSecurity([]Rule{rule}, nil, EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil); err == nil {
				t.Fatal("local approval includes public addresses")
			}
		})
	}
	for _, prefix := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7", "fd12::/32"} {
		t.Run(prefix, func(t *testing.T) {
			rule := Rule{ID: "local", TenantID: testTenant, Kind: VLLM, BaseURL: "http://approved.example:8000/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix(prefix)}}
			if _, err := NewSecurity([]Rule{rule}, nil, EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil); err != nil {
				t.Fatal("valid private range rejected", err)
			}
		})
	}
}

func TestLocalTransportRejectsPublicAddressWithOverbroadRule(t *testing.T) {
	// Defense at connection time, even if an invalid rule reaches a guard from
	// trusted process code. The actual M1 transport must never contact this IP.
	rule := Rule{ID: "local", TenantID: testTenant, Kind: VLLM, BaseURL: "http://approved.example:8000/v1", Local: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	dns := &fixedDNS{addresses: []netip.Addr{netip.MustParseAddr("11.0.0.1")}}
	security, err := NewSecurity([]Rule{rule}, dns, EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil)
	if err != nil {
		t.Fatal(err)
	}
	g, err := security.Bind(testTenant, VLLM, rule.ID, rule.BaseURL)
	if err != nil {
		t.Fatal(err)
	}
	g.rule.PrivateNetworks = []netip.Prefix{netip.MustParsePrefix("10.0.0.0/7")}
	if _, err = g.addresses(context.Background()); err == nil {
		t.Fatal("public address classified as local")
	}
	client, err := compatible.New(provider.Config{BaseURL: g.base.String(), EndpointPolicy: g, Target: inference.Target{Identity: inference.Identity{ProviderID: "p", ModelID: "registered-model", Version: "v", EndpointID: "e"}, ModelCapabilities: caps(), EndpointCapabilities: caps()}, Timeout: time.Second, MaxResponseBytes: 1 << 20}, compatible.VLLM)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err = client.Complete(context.Background(), request(), 1); err == nil {
		t.Fatal("actual transport accepted public local destination")
	}
}
