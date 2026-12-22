// migrate runs Goose with a distinct operator DSN, never the runtime pool.
package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"hybrid-ai-gateway/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "migration failed; check operator role and database availability")
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) != 2 || (os.Args[1] != "up" && os.Args[1] != "down") {
		return fmt.Errorf("use migrate up or down")
	}
	dsn := os.Getenv("GATEWAY_MIGRATION_DATABASE_URL")
	if dsn == "" {
		return fmt.Errorf("operator DSN required")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Earlier M2-only binaries omitted foundation migrations 1 and 2. Backfill
	// those additive migrations on existing M2 databases as well as fresh ones.
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.Files, goose.WithAllowOutofOrder(true))
	if err != nil {
		return err
	}
	if os.Args[1] == "up" {
		_, err = provider.Up(ctx)
	} else {
		_, err = provider.Down(ctx)
	}
	return err
}
