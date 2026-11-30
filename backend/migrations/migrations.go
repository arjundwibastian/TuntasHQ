package migrations

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed *.sql
var files embed.FS

func Check(ctx context.Context, pool *pgxpool.Pool) error {
	entries, err := files.ReadDir(".")
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		body, err := files.ReadFile(name)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(body)
		var applied string
		if err := pool.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE name=$1", name).Scan(&applied); err != nil || applied != hex.EncodeToString(sum[:]) {
			return fmt.Errorf("missing or incompatible migration %s; run go run ./cmd/migrate", name)
		}
	}
	return nil
}

func Apply(ctx context.Context, pool *pgxpool.Pool) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(74810321)"); err != nil {
			return fmt.Errorf("acquire migration lock: %w", err)
		}
		if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
   name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT clock_timestamp()
  )`); err != nil {
			return fmt.Errorf("initialize migration ledger: %w", err)
		}
		entries, err := files.ReadDir(".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			name := entry.Name()
			body, err := files.ReadFile(name)
			if err != nil {
				return err
			}
			sum := sha256.Sum256(body)
			expected := hex.EncodeToString(sum[:])
			var applied string
			err = tx.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE name=$1", name).Scan(&applied)
			switch err {
			case nil:
				if applied != expected {
					return fmt.Errorf("migration %s checksum differs", name)
				}
			case pgx.ErrNoRows:
				if _, err := tx.Exec(ctx, string(body)); err != nil {
					if issue, ok := err.(*pgconn.PgError); ok {
						return fmt.Errorf("migration %s failed (SQLSTATE %s)", name, issue.Code)
					}
					return fmt.Errorf("migration %s failed", name)
				}
				if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations (name,checksum) VALUES ($1,$2)", name, expected); err != nil {
					return fmt.Errorf("record migration %s: %w", name, err)
				}
			default:
				return err
			}
		}
		return nil
	})
}
