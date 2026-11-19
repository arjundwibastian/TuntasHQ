package reporters

import (
	"context"

	"tuntashq/internal/database"
	"tuntashq/internal/validate"
)

const columns = "id,username,department_name,phone,active,binding_id,phone_bound_at,created_at,updated_at"

type Reporter struct {
	ID             string             `db:"id" json:"id"`
	Username       *string            `db:"username" json:"username"`
	DepartmentName string             `db:"department_name" json:"department_name"`
	Phone          string             `db:"phone" json:"phone"`
	Active         bool               `db:"active" json:"active"`
	BindingID      string             `db:"binding_id" json:"binding_id"`
	PhoneBoundAt   database.Timestamp `db:"phone_bound_at" json:"phone_bound_at"`
	CreatedAt      database.Timestamp `db:"created_at" json:"created_at"`
	UpdatedAt      database.Timestamp `db:"updated_at" json:"updated_at"`
}
type Repository struct{ DB database.Queryer }

func (r Repository) Find(ctx context.Context, id string, lock bool) (Reporter, error) {
	sql := "SELECT " + columns + " FROM reporters WHERE id=$1"
	if lock {
		sql += " FOR UPDATE"
	}
	return database.One[Reporter](ctx, r.DB, sql, id)
}
func (r Repository) ByPhoneLocked(ctx context.Context, phone string) (Reporter, error) {
	return database.One[Reporter](ctx, r.DB, "SELECT "+columns+" FROM reporters WHERE phone=$1 FOR UPDATE", phone)
}
func (r Repository) List(ctx context.Context, page validate.Page) ([]Reporter, error) {
	return database.Many[Reporter](ctx, r.DB, "SELECT "+columns+" FROM reporters ORDER BY created_at,id LIMIT $1 OFFSET $2", page.Limit, (page.Page-1)*page.Limit)
}
func (r Repository) Create(ctx context.Context, input Input, hash string) (Reporter, error) {
	return database.One[Reporter](ctx, r.DB, "INSERT INTO reporters(department_name,phone,active,username,password_hash) VALUES ($1,$2,$3,$4,$5) RETURNING "+columns, input.DepartmentName, input.Phone, input.Active, input.Username, hash)
}
func (r Repository) Update(ctx context.Context, current Reporter, rebind bool, hash *string) (Reporter, error) {
	return database.One[Reporter](ctx, r.DB, `UPDATE reporters SET department_name=$2,phone=$3,active=$4,
 binding_id=CASE WHEN $5 THEN gen_random_uuid() ELSE binding_id END,
 phone_bound_at=CASE WHEN $5 THEN clock_timestamp() ELSE phone_bound_at END,updated_at=clock_timestamp(),username=$6,password_hash=COALESCE($7,password_hash)
 WHERE id=$1 RETURNING `+columns, current.ID, current.DepartmentName, current.Phone, current.Active, rebind, current.Username, hash)
}
func (r Repository) Delete(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "DELETE FROM reporters WHERE id=$1", id)
	return err
}
func (r Repository) RevokeSessions(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "DELETE FROM reporter_sessions WHERE reporter_id=$1", id)
	return err
}
