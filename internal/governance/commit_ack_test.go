//go:build integration

package governance

import (
	"context"
	"encoding/binary"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/audit"
	"hybrid-ai-gateway/internal/catalog"
	"hybrid-ai-gateway/internal/configuration"
	"hybrid-ai-gateway/internal/tenant"
	"io"
	"net"
	"net/netip"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A wire proxy drops the first COMMIT CommandComplete after PostgreSQL has
// committed. It never inspects or logs authentication or credential values.
// Tests use an isolated local cluster with TLS disabled only for the proxy.
func lostAckProxy(t *testing.T, target string, denyReadback bool) (string, *atomic.Bool) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var dropped atomic.Bool
	var connections sync.Map
	t.Cleanup(func() {
		_ = listener.Close()
		connections.Range(func(key, value any) bool { _ = key.(net.Conn).Close(); return true })
	})
	go func() {
		for {
			client, err := listener.Accept()
			if err != nil {
				return
			}
			connections.Store(client, true)
			go func() {
				defer connections.Delete(client)
				defer client.Close()
				server, err := net.DialTimeout("tcp", target, time.Second)
				if err != nil {
					return
				}
				connections.Store(server, true)
				defer connections.Delete(server)
				defer server.Close()
				var committing atomic.Bool
				go func() {
					var err error
					defer server.Close()
					var header [4]byte
					if _, err = io.ReadFull(client, header[:]); err != nil {
						return
					}
					n := binary.BigEndian.Uint32(header[:])
					if n < 8 || n > 1<<20 {
						return
					}
					startup := make([]byte, n-4)
					if _, err = io.ReadFull(client, startup); err != nil {
						return
					}
					if _, err = server.Write(append(header[:], startup...)); err != nil {
						return
					}
					for {
						kind, payload, err := readPGFrame(client)
						if err != nil {
							return
						}
						if kind == 'Q' && strings.EqualFold(strings.Trim(string(payload), "\x00 \r\n"), "commit") {
							committing.Store(true)
						}
						if err = writePGFrame(server, kind, payload); err != nil {
							return
						}
					}
				}()
				for {
					kind, payload, err := readPGFrame(server)
					if err != nil {
						return
					}
					if committing.Load() && kind == 'C' && strings.HasPrefix(string(payload), "COMMIT") && dropped.CompareAndSwap(false, true) {
						if denyReadback {
							_ = listener.Close()
						}
						return
					}
					if err = writePGFrame(client, kind, payload); err != nil {
						return
					}
				}
			}()
		}
	}()
	return listener.Addr().String(), &dropped
}
func readPGFrame(reader io.Reader) (byte, []byte, error) {
	var header [5]byte
	if _, err := io.ReadFull(reader, header[:]); err != nil {
		return 0, nil, err
	}
	n := binary.BigEndian.Uint32(header[1:])
	if n < 4 || n > 1<<24 {
		return 0, nil, io.ErrUnexpectedEOF
	}
	body := make([]byte, n-4)
	_, err := io.ReadFull(reader, body)
	return header[0], body, err
}
func writePGFrame(writer io.Writer, kind byte, body []byte) error {
	frame := make([]byte, 5+len(body))
	frame[0] = kind
	binary.BigEndian.PutUint32(frame[1:], uint32(4+len(body)))
	copy(frame[5:], body)
	_, err := writer.Write(frame)
	return err
}

func TestPolicyLostCommitAcknowledgement(t *testing.T) {
	f := newCatalogFixture(t)
	a, _ := f.principal(t)
	s, spec := setup(t, f, a, "")
	ctx := context.Background()
	for _, unavailable := range []bool{false, true} {
		t.Run(map[bool]string{false: "confirmed", true: "unknown"}[unavailable], func(t *testing.T) {
			p, err := s.Create(ctx, a, "", "Lost ACK")
			requireOK(t, err)
			spec = spec.Clone()
			spec.Aliases = []string{map[bool]string{false: "confirmed", true: "unknown"}[unavailable]}
			v, p, err := s.CreateVersion(ctx, a, p.ID, p.Revision, spec)
			requireOK(t, err)
			u, err := url.Parse(f.appDSN)
			requireOK(t, err)
			address, dropped := lostAckProxy(t, u.Host, unavailable)
			u.Host = address
			cfg, err := pgxpool.ParseConfig(u.String())
			requireOK(t, err)
			cfg.MaxConns = 2
			cfg.ConnConfig.ConnectTimeout = time.Second
			pool, err := pgxpool.NewWithConfig(ctx, cfg)
			requireOK(t, err)
			defer pool.Close()
			ts, err := tenant.NewStore(pool, audit.Store{})
			requireOK(t, err)
			reg, err := catalog.NewStore(ts, securityForActor(t, a))
			requireOK(t, err)
			cache, _ := configuration.NewMemory(16)
			proxied, err := NewStore(ts, reg, cache, nil)
			requireOK(t, err)
			result, err := proxied.Publish(ctx, a, p.ID, v.ID, p.Revision)
			if !dropped.Load() {
				t.Fatal("COMMIT ACK not dropped")
			}
			if unavailable {
				if !errors.Is(err, tenant.ErrUnknownOutcome) || result.ID != "" {
					t.Fatal("unknown outcome misreported", err)
				}
			} else {
				requireOK(t, err)
				if result.ActiveVersionID != v.ID {
					t.Fatal("readback missing result")
				}
			}
			var count int
			requireOK(t, f.admin.QueryRow(ctx, "SELECT count(*) FROM audit.events WHERE tenant_id=$1 AND resource_id=$2 AND action='policy.publish'", a.TenantID(), p.ID).Scan(&count))
			if count != 1 {
				t.Fatal("publication replayed or lost audit")
			}
			stored, err := s.Get(ctx, a, p.ID)
			requireOK(t, err)
			if stored.ActiveVersionID != v.ID || stored.Revision != p.Revision+1 {
				t.Fatal("commit state incorrect")
			}
		})
	}
}

func securityForActor(t *testing.T, a tenant.AuthContext) *catalog.Security {
	t.Helper()
	rules := []catalog.Rule{{ID: "local", TenantID: a.TenantID(), Kind: catalog.VLLM, BaseURL: "http://127.0.0.1:8000/v1", Local: true, AllowLoopback: true, PrivateNetworks: []netip.Prefix{netip.MustParsePrefix("127.0.0.1/32")}}}
	security, err := catalog.NewSecurity(rules, nil, catalog.EgressFunc(func(context.Context, string, netip.AddrPort) error { return nil }), nil)
	requireOK(t, err)
	return security
}
