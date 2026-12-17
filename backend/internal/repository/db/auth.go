package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

func (s *Store) FindCredential(ctx context.Context, reporter bool, username string) (usecase.Credential, error) {
	var c usecase.Credential
	query := "SELECT id,username,'' AS department,password_hash FROM admins WHERE username=$1"
	if reporter {
		query = "SELECT id,username,department_name,password_hash FROM reporters WHERE username=$1 AND active AND password_hash IS NOT NULL"
	}
	err := s.pool.QueryRow(ctx, query, username).Scan(&c.Actor.ID, &c.Actor.Username, &c.Actor.Department, &c.Hash)
	return c, translate(err)
}
func (s *Store) CreateSession(ctx context.Context, reporter bool, c usecase.Credential, digest string) (time.Time, error) {
	var expires time.Time
	if !reporter {
		err := s.pool.QueryRow(ctx, `INSERT INTO admin_sessions(admin_id,token_hash,expires_at)
   SELECT id,$2,clock_timestamp()+interval '1 hour' FROM admins WHERE id=$1 AND password_hash=$3 AND username=$4
   RETURNING expires_at`, c.Actor.ID, digest, c.Hash, c.Actor.Username).Scan(&expires)
		if errors.Is(err, pgx.ErrNoRows) {
			return expires, domain.Unauthorized
		}
		return expires, translate(err)
	}
	err := s.write(ctx, func(tx pgx.Tx) error {
		var current bool
		err := tx.QueryRow(ctx, "SELECT active AND username=$2 AND password_hash=$3 FROM reporters WHERE id=$1 FOR UPDATE", c.Actor.ID, c.Actor.Username, c.Hash).Scan(&current)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !current) {
			return domain.Unauthorized
		}
		if err != nil {
			return err
		}
		return tx.QueryRow(ctx, `INSERT INTO reporter_sessions(reporter_id,token_hash,expires_at)
   VALUES($1,$2,clock_timestamp()+interval '1 hour') RETURNING expires_at`, c.Actor.ID, digest).Scan(&expires)
	})
	return expires, err
}
func (s *Store) FindActor(ctx context.Context, reporter bool, digest string) (domain.Actor, error) {
	query := `SELECT a.id,a.username,'' AS department FROM admin_sessions s JOIN admins a ON a.id=s.admin_id
  WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp()`
	if reporter {
		query = `SELECT r.id,r.username,r.department_name FROM reporter_sessions s JOIN reporters r ON r.id=s.reporter_id
  WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND r.active AND r.username IS NOT NULL`
	}
	var a domain.Actor
	err := s.pool.QueryRow(ctx, query, digest).Scan(&a.ID, &a.Username, &a.Department)
	if errors.Is(err, pgx.ErrNoRows) {
		return a, domain.Unauthorized
	}
	return a, translate(err)
}
func (s *Store) DeleteSession(ctx context.Context, reporter bool, digest string) error {
	query := "DELETE FROM admin_sessions WHERE token_hash=$1"
	if reporter {
		query = "DELETE FROM reporter_sessions WHERE token_hash=$1"
	}
	_, err := s.pool.Exec(ctx, query, digest)
	return translate(err)
}
func (s *Store) SetupAdmin(ctx context.Context, username, hash string) error {
	_, err := s.pool.Exec(ctx, "INSERT INTO admins(username,password_hash) VALUES($1,$2)", username, hash)
	return translate(err)
}
