package db

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"tuntashq/internal/domain"
)

type Store struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Store { return &Store{pool: pool} }

type scanner interface{ Scan(...any) error }

func translate(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Missing
	}
	if errors.Is(err, domain.DraftWriteRejected) {
		return fmt.Errorf("%w: %w", domain.Unavailable, domain.DraftWriteRejected)
	}
	var sqlErr *pgconn.PgError
	if errors.As(err, &sqlErr) {
		switch sqlErr.Code {
		case "23505":
			return fmt.Errorf("%w: the record already exists", domain.Conflict)
		case "23514", "23502", "22001", "22P02":
			return domain.Invalid
		case "40001", "40P01", "57014", "55P03", "57P01":
			return domain.Unavailable
		}
		return fmt.Errorf("database operation failed (SQLSTATE %s)", sqlErr.Code)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || pgconn.SafeToRetry(err) {
		return domain.Unavailable
	}
	// Keep connection fields, SQL parameters and provider payloads out of HTTP logs.
	for _, expected := range []error{domain.Invalid, domain.Unauthorized, domain.Forbidden, domain.Conflict, domain.Missing, domain.Unavailable} {
		if errors.Is(err, expected) {
			return err
		}
	}
	return fmt.Errorf("database operation failed (%T)", err)
}
func (s *Store) write(ctx context.Context, work func(pgx.Tx) error) error {
	return translate(pgx.BeginFunc(ctx, s.pool, work))
}
func (s *Store) snapshot(ctx context.Context, work func(pgx.Tx) error) error {
	return translate(pgx.BeginTxFunc(ctx, s.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, work))
}
