package database

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Files are read unchanged from their original location; no new migration ledger is introduced.
func Migrate(ctx context.Context, pool *pgxpool.Pool, directory string) error {
	entries, err := os.ReadDir(directory)
	if err != nil {
		return err
	}
	var names []string
	valid := regexp.MustCompile(`^\d+.*\.sql$`)
	for _, entry := range entries {
		if !entry.IsDir() && valid.MatchString(entry.Name()) {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	return Transaction(ctx, pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(74810321)"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "CREATE TABLE IF NOT EXISTS schema_migrations (name text PRIMARY KEY, checksum text NOT NULL, applied_at timestamptz NOT NULL DEFAULT clock_timestamp())"); err != nil {
			return err
		}
		for _, name := range names {
			body, err := os.ReadFile(filepath.Join(directory, name))
			if err != nil {
				return err
			}
			hash := sha256.Sum256(body)
			checksum := hex.EncodeToString(hash[:])
			var existing string
			err = tx.QueryRow(ctx, "SELECT checksum FROM schema_migrations WHERE name=$1", name).Scan(&existing)
			if err == nil {
				if existing != checksum {
					return fmt.Errorf("applied migration changed: %s", name)
				}
				continue
			}
			if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if _, err = tx.Exec(ctx, string(body)); err != nil {
				return fmt.Errorf("migration %s: %w", name, err)
			}
			if _, err = tx.Exec(ctx, "INSERT INTO schema_migrations(name,checksum) VALUES ($1,$2)", name, checksum); err != nil {
				return err
			}
		}
		return nil
	})
}
