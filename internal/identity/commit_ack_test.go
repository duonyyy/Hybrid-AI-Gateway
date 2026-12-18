//go:build integration

package identity

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"hybrid-ai-gateway/internal/tenant"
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

func TestLostCommitAcknowledgement(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	for _, unavailable := range []bool{false, true} {
		name := "readback_confirms_commit"
		if unavailable {
			name = "readback_unavailable_preserves_unknown"
		}
		t.Run(name, func(t *testing.T) {
			a, _ := f.principal(t)
			u, err := url.Parse(f.appDSN)
			if err != nil {
				t.Fatal(err)
			}
			address, dropped := lostAckProxy(t, u.Host, unavailable)
			u.Host = address
			config, err := pgxpool.ParseConfig(u.String())
			if err != nil {
				t.Fatal(err)
			}
			config.MaxConns = 2
			config.ConnConfig.ConnectTimeout = time.Second
			pool, err := pgxpool.NewWithConfig(ctx, config)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			store, err := tenant.NewStore(pool, tenant.AuditFunc(func(context.Context, pgx.Tx, tenant.AuditEvent) error { return nil }))
			if err != nil {
				t.Fatal(err)
			}
			result, err := store.CreateProject(ctx, a, "Lost ACK")
			if !dropped.Load() {
				t.Fatal("COMMIT acknowledgement not dropped")
			}
			if unavailable {
				if !errors.Is(err, tenant.ErrUnknownOutcome) || result.ID != "" {
					t.Fatal("ambiguous commit was replayed or misreported", err)
				}
			} else if err != nil || result.ID == "" {
				t.Fatal("committed write not resolved", err)
			}
			var count int
			if err = f.admin.QueryRow(ctx, "SELECT count(*) FROM identity.projects WHERE tenant_id=$1 AND name='Lost ACK'", a.TenantID()).Scan(&count); err != nil || count != 1 {
				t.Fatal("commit evidence", count, err)
			}
		})
	}
}

func TestBootstrapLostCommitAcknowledgement(t *testing.T) {
	f := newPGFixture(t)
	ctx := context.Background()
	for _, unavailable := range []bool{false, true} {
		name := "confirmed"
		if unavailable {
			name = "unknown"
		}
		t.Run(name, func(t *testing.T) {
			u, err := url.Parse(f.appDSN)
			if err != nil {
				t.Fatal(err)
			}
			u.User = url.User(f.boot.Config().ConnConfig.User)
			address, dropped := lostAckProxy(t, u.Host, unavailable)
			u.Host = address
			config, err := pgxpool.ParseConfig(u.String())
			if err != nil {
				t.Fatal(err)
			}
			config.MaxConns = 2
			config.ConnConfig.ConnectTimeout = time.Second
			pool, err := pgxpool.NewWithConfig(ctx, config)
			if err != nil {
				t.Fatal(err)
			}
			defer pool.Close()
			created, key, secret, err := Provision(ctx, pool, "Bootstrap ACK")
			if !dropped.Load() {
				t.Fatal("bootstrap COMMIT acknowledgement not dropped")
			}
			if unavailable {
				var unknown *tenant.UnknownOutcome
				if !errors.As(err, &unknown) || secret.Reveal() != "" || created.ID != "" || key.ID != "" || unknown.TenantID == "" || unknown.ResourceID == "" {
					t.Fatal("unsafe bootstrap unknown outcome", err)
				}
			} else {
				if err != nil || created.ID == "" || secret.Reveal() == "" {
					t.Fatal("bootstrap readback failed", err)
				}
				decision, err := f.auth.Authenticate(ctx, secret.Reveal())
				if err != nil || decision.TenantID() != created.ID {
					t.Fatal("recovered bootstrap key invalid", err)
				}
			}
		})
	}
}
