package auth

import (
	"context"

	"tuntashq/internal/database"
)

type credentials struct {
	ID           string `db:"id"`
	Username     string `db:"username"`
	PasswordHash string `db:"password_hash"`
}
type repository struct{ db database.Queryer }

func (r repository) credentials(ctx context.Context, username string) (credentials, error) {
	return database.One[credentials](ctx, r.db, "SELECT id,username,password_hash FROM admins WHERE username=$1", username)
}
func (r repository) session(ctx context.Context, id, hash string) (database.Timestamp, error) {
	var expiry database.Timestamp
	err := r.db.QueryRow(ctx, "INSERT INTO admin_sessions(admin_id,token_hash,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour') RETURNING expires_at", id, hash).Scan(&expiry)
	return expiry, err
}
func (r repository) authenticate(ctx context.Context, hash string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, "SELECT s.admin_id FROM admin_sessions s JOIN admins a ON a.id=s.admin_id WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp()", hash).Scan(&id)
	return id, err
}
func (r repository) setup(ctx context.Context, username, passwordHash string) (string, error) {
	var id string
	err := r.db.QueryRow(ctx, "INSERT INTO admins(username,password_hash) VALUES ($1,$2) RETURNING id", username, passwordHash).Scan(&id)
	return id, err
}
