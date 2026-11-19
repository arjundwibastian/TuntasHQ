package portal

import (
	"context"
	"strings"

	"tuntashq/internal/database"
	"tuntashq/internal/validate"
)

type Account struct {
	ID             string `db:"id" json:"id"`
	Username       string `db:"username" json:"username"`
	DepartmentName string `db:"department_name" json:"department_name"`
}
type credentials struct {
	ID             string  `db:"id"`
	Username       *string `db:"username"`
	DepartmentName string  `db:"department_name"`
	PasswordHash   *string `db:"password_hash"`
	Active         bool    `db:"active"`
}

// This type is intentionally independent of administrative ticket models.
type Ticket struct {
	ID             string              `db:"id" json:"id"`
	Reference      string              `db:"reference" json:"reference"`
	DepartmentName string              `db:"department_name" json:"department_name"`
	Problem        string              `db:"problem" json:"problem"`
	Location       string              `db:"location" json:"location"`
	Status         string              `db:"status" json:"status"`
	CreatedAt      database.Timestamp  `db:"created_at" json:"created_at"`
	UpdatedAt      database.Timestamp  `db:"updated_at" json:"updated_at"`
	ResolvedAt     *database.Timestamp `db:"resolved_at" json:"resolved_at"`
}
type Query struct {
	validate.Page
	Search, Status, Department *string
}
type List struct {
	Data        []Ticket `json:"data"`
	Total       int      `json:"total"`
	Departments []string `json:"departments"`
	validate.Page
}
type repository struct{ db database.Queryer }

const ticketColumns = "id,reference,department_name,problem,location,status,created_at,updated_at,resolved_at"

func (r repository) credentials(ctx context.Context, username string) (credentials, error) {
	return database.One[credentials](ctx, r.db, "SELECT id,username,department_name,password_hash,active FROM reporters WHERE username=$1", username)
}
func (r repository) lockedCredentials(ctx context.Context, id string) (credentials, error) {
	return database.One[credentials](ctx, r.db, "SELECT id,username,department_name,password_hash,active FROM reporters WHERE id=$1 FOR UPDATE", id)
}
func (r repository) createSession(ctx context.Context, id, hash string) error {
	if _, err := r.db.Exec(ctx, "DELETE FROM reporter_sessions WHERE reporter_id=$1 AND expires_at<=clock_timestamp()", id); err != nil {
		return err
	}
	_, err := r.db.Exec(ctx, "INSERT INTO reporter_sessions(token_hash,reporter_id,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour')", hash, id)
	return err
}
func (r repository) authenticate(ctx context.Context, hash string) (Account, error) {
	return database.One[Account](ctx, r.db, `SELECT r.id,r.username,r.department_name FROM reporter_sessions s JOIN reporters r ON r.id=s.reporter_id
 WHERE s.token_hash=$1 AND s.expires_at>clock_timestamp() AND r.active AND r.username IS NOT NULL`, hash)
}
func (r repository) revoke(ctx context.Context, hash string) error {
	_, err := r.db.Exec(ctx, "DELETE FROM reporter_sessions WHERE token_hash=$1", hash)
	return err
}
func (r repository) ticket(ctx context.Context, id string) (Ticket, error) {
	return database.One[Ticket](ctx, r.db, "SELECT "+ticketColumns+" FROM tickets WHERE id=$1", id)
}
func (r repository) list(ctx context.Context, input Query) (List, error) {
	var search *string
	if input.Search != nil && *input.Search != "" {
		escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(*input.Search)
		pattern := "%" + escaped + "%"
		search = &pattern
	}
	values := []any{search, input.Status, input.Department}
	where := " WHERE ($1::text IS NULL OR reference ILIKE $1 OR problem ILIKE $1) AND ($2::text IS NULL OR status=$2) AND ($3::text IS NULL OR department_name=$3)"
	data, err := database.Many[Ticket](ctx, r.db, "SELECT "+ticketColumns+" FROM tickets"+where+" ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5", append(values, input.Limit, (input.Page.Page-1)*input.Limit)...)
	if err != nil {
		return List{}, err
	}
	result := List{Data: data, Page: input.Page, Departments: []string{}}
	if err = r.db.QueryRow(ctx, "SELECT count(*)::integer FROM tickets"+where, values...).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := r.db.Query(ctx, "SELECT DISTINCT department_name FROM tickets ORDER BY department_name")
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err = rows.Scan(&name); err != nil {
			return result, err
		}
		result.Departments = append(result.Departments, name)
	}
	return result, rows.Err()
}
