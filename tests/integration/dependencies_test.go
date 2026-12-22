//go:build integration

package integration

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"hybrid-ai-gateway/internal/platform/cache"
	"hybrid-ai-gateway/internal/platform/persistence"
	"hybrid-ai-gateway/migrations"
)

func TestPostgreSQLFoundationMigrationsAndRoles(t *testing.T) {
	dsn := os.Getenv("M2_TEST_ADMIN_DSN")
	if dsn == "" {
		t.Fatal("M2_TEST_ADMIN_DSN is required for real PostgreSQL integration verification")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	suffix := strings.ReplaceAll(newUUID(t), "-", "")[:12]
	dbName := "m0_" + suffix
	appRole := "m0_app_" + suffix

	if _, err := admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{dbName}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanCtx, cleanCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cleanCancel()
		_, _ = admin.Exec(cleanCtx, "DROP DATABASE IF EXISTS "+pgx.Identifier{dbName}.Sanitize()+" WITH (FORCE)")
		_, _ = admin.Exec(cleanCtx, "DROP ROLE IF EXISTS "+pgx.Identifier{appRole}.Sanitize())
	})

	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = dbName
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()

	provider, err := goose.NewProvider(goose.DialectPostgres, sqlDB, migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose up failed: %v", err)
	}
	for {
		version, err := provider.GetDBVersion(ctx)
		if err != nil {
			t.Fatalf("read goose version failed: %v", err)
		}
		if version == 0 {
			break
		}
		res, err := provider.Down(ctx)
		if err != nil {
			t.Fatalf("goose down failed: %v", err)
		}
		if res == nil {
			t.Fatal("goose down returned no result before reaching version zero")
		}
	}
	if _, err := provider.Up(ctx); err != nil {
		t.Fatalf("goose re-up failed: %v", err)
	}

	dbPool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer dbPool.Close()

	for _, q := range []string{
		"CREATE ROLE " + pgx.Identifier{appRole}.Sanitize() + " LOGIN NOSUPERUSER NOBYPASSRLS NOCREATEROLE NOCREATEDB NOREPLICATION",
		"GRANT hgw_app TO " + pgx.Identifier{appRole}.Sanitize(),
	} {
		if _, err := dbPool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}

	// Superuser/admin DSN must be rejected by ValidateAppRole.
	if err := persistence.ValidateAppRole(ctx, dbPool); !errors.Is(err, persistence.ErrUnsafeRole) {
		t.Fatalf("expected ErrUnsafeRole for admin DSN, got %v", err)
	}

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	parsed.User = url.User(appRole)
	parsed.Path = "/" + dbName

	appPool, err := persistence.Open(ctx, parsed.String())
	if err != nil {
		t.Fatalf("persistence.Open failed for restricted app role: %v", err)
	}
	defer appPool.Close()

	// Restricted app role can read foundation_info via USAGE+SELECT, never CREATE in gateway_meta.
	var id int16
	if err := appPool.QueryRow(ctx, "SELECT id FROM gateway_meta.foundation_info").Scan(&id); err != nil || id != 1 {
		t.Fatalf("expected foundation_info row id=1, got id=%d err=%v", id, err)
	}
	if _, err := appPool.Exec(ctx, "CREATE TABLE gateway_meta.forbidden(x int)"); err == nil {
		t.Fatalf("restricted app role unexpectedly allowed DDL in gateway_meta")
	}

	// BeginTenant enforces transaction-local tenant scope and discards rolled back state.
	tenantID := newUUID(t)
	tx, err := persistence.BeginTenant(ctx, appPool, tenantID)
	if err != nil {
		t.Fatalf("BeginTenant failed: %v", err)
	}
	var gotTenant string
	if err := tx.QueryRow(ctx, "SELECT current_setting('app.tenant_id', true)").Scan(&gotTenant); err != nil || gotTenant != tenantID {
		persistence.Rollback(tx)
		t.Fatalf("expected transaction-local tenant %q, got %q (err=%v)", tenantID, gotTenant, err)
	}
	persistence.Rollback(tx)

	var leaked string
	if err := appPool.QueryRow(ctx, "SELECT COALESCE(current_setting('app.tenant_id', true), '')").Scan(&leaked); err != nil {
		t.Fatal(err)
	}
	if leaked != "" {
		t.Fatalf("tenant context leaked onto pooled connection: %q", leaked)
	}
}

func TestValkeyClientIntegration(t *testing.T) {
	valkeyURL := os.Getenv("M0_TEST_VALKEY_URL")
	if valkeyURL == "" {
		valkeyURL = os.Getenv("M0_TEST_REDIS_URL")
	}
	if valkeyURL == "" {
		t.Fatal("M0_TEST_VALKEY_URL is required for real Valkey/Redis integration verification")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	client, err := cache.Open(ctx, valkeyURL)
	if err != nil {
		t.Fatalf("cache.Open failed: %v", err)
	}
	defer func() {
		if err := client.Close(); err != nil {
			t.Fatalf("cache.Close failed: %v", err)
		}
	}()

	key := "m0:test:" + newUUID(t)
	if err := client.Set(ctx, key, []byte("ok-valkey"), 30*time.Second); err != nil {
		t.Fatalf("cache.Set failed: %v", err)
	}
	got, err := client.Get(ctx, key)
	if err != nil || string(got) != "ok-valkey" {
		t.Fatalf("cache.Get got %q err=%v", string(got), err)
	}
	if err := client.Delete(ctx, key); err != nil {
		t.Fatalf("cache.Delete failed: %v", err)
	}
	if _, err := client.Get(ctx, key); !errors.Is(err, cache.ErrMiss) {
		t.Fatalf("expected ErrMiss after delete, got %v", err)
	}
}

// Existing M2 databases must receive the two formerly omitted foundation
// migrations without rewriting immutable M2 records or the migration history.
func TestFoundationBackfillOnM2Database(t *testing.T) {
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
	name := "upgrade_" + strings.ReplaceAll(newUUID(t), "-", "")[:12]
	if _, err = admin.Exec(ctx, "CREATE DATABASE "+pgx.Identifier{name}.Sanitize()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		c, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		if _, err := admin.Exec(c, "DROP DATABASE "+pgx.Identifier{name}.Sanitize()+" WITH (FORCE)"); err != nil {
			t.Error("cleanup failed")
		}
	}()
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal("invalid isolated DSN")
	}
	cfg.ConnConfig.Database = name
	sqlDB := stdlib.OpenDB(*cfg.ConnConfig)
	defer sqlDB.Close()
	legacy := fstest.MapFS{}
	for _, file := range []string{"00200_identity.sql", "00210_catalog.sql", "00220_routing_audit.sql"} {
		b, err := migrations.Files.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		legacy[file] = &fstest.MapFile{Data: b}
	}
	p, err := goose.NewProvider(goose.DialectPostgres, sqlDB, legacy)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = p.Up(ctx); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid isolated DSN")
	}
	u.Path = "/" + name
	cmd := exec.CommandContext(ctx, "go", "run", "-buildvcs=false", "./cmd/migrate", "up")
	cmd.Dir = "../.."
	cmd.Env = append(os.Environ(), "GATEWAY_MIGRATION_DATABASE_URL="+u.String())
	if _, err = cmd.CombinedOutput(); err != nil {
		t.Fatal("CLI foundation backfill failed (output redacted)", err)
	}
	var count int
	if err = sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM gateway_meta.foundation_info WHERE id=1").Scan(&count); err != nil || count != 1 {
		t.Fatal("foundation backfill missing", err)
	}
	if err = sqlDB.QueryRowContext(ctx, "SELECT count(*) FROM goose_db_version WHERE is_applied AND version_id IN (1,2,200,210,220)").Scan(&count); err != nil || count != 5 {
		t.Fatal("migration history incomplete", err)
	}
}

func newUUID(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}
