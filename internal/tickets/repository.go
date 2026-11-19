package tickets

import (
	"context"

	"tuntashq/internal/database"
	"tuntashq/internal/validate"
)

type Ticket struct {
	ID             string              `db:"id" json:"id"`
	Reference      string              `db:"reference" json:"reference"`
	ReporterID     *string             `db:"reporter_id" json:"reporter_id"`
	SessionID      string              `db:"session_id" json:"session_id"`
	DepartmentName string              `db:"department_name" json:"department_name"`
	Problem        string              `db:"problem" json:"problem"`
	Location       string              `db:"location" json:"location"`
	Status         string              `db:"status" json:"status"`
	CreatedAt      database.Timestamp  `db:"created_at" json:"created_at"`
	UpdatedAt      database.Timestamp  `db:"updated_at" json:"updated_at"`
	ResolvedAt     *database.Timestamp `db:"resolved_at" json:"resolved_at"`
}
type Action struct {
	ID        string              `db:"id" json:"id"`
	TicketID  string              `db:"ticket_id" json:"ticket_id"`
	Kind      string              `db:"kind" json:"kind"`
	Details   string              `db:"details" json:"details"`
	CreatedBy string              `db:"created_by" json:"created_by"`
	CreatedAt database.Timestamp  `db:"created_at" json:"created_at"`
	UpdatedBy *string             `db:"updated_by" json:"updated_by"`
	UpdatedAt *database.Timestamp `db:"updated_at" json:"updated_at"`
}
type Detail struct {
	Ticket
	Actions []Action `json:"actions"`
}
type Query struct {
	validate.Page
	Status *string
}
type Repository struct{ DB database.Queryer }

func (r Repository) Submit(ctx context.Context, sessionID, reporterID, department, problem, location string) (Ticket, error) {
	return database.One[Ticket](ctx, r.DB, "INSERT INTO tickets(session_id,reporter_id,department_name,problem,location) VALUES ($1,$2,$3,$4,$5) RETURNING *", sessionID, reporterID, department, problem, location)
}
func (r Repository) List(ctx context.Context, input Query) ([]Ticket, error) {
	return database.Many[Ticket](ctx, r.DB, "SELECT * FROM tickets WHERE ($1::text IS NULL OR status=$1) ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3", input.Status, input.Limit, (input.Page.Page-1)*input.Limit)
}
func (r Repository) Find(ctx context.Context, id string, lock bool) (Ticket, error) {
	sql := "SELECT * FROM tickets WHERE id=$1"
	if lock {
		sql += " FOR UPDATE"
	}
	return database.One[Ticket](ctx, r.DB, sql, id)
}
func (r Repository) Actions(ctx context.Context, id string) ([]Action, error) {
	return database.Many[Action](ctx, r.DB, "SELECT * FROM ticket_actions WHERE ticket_id=$1 ORDER BY created_at,id", id)
}
func (r Repository) Action(ctx context.Context, id, actionID string) (Action, error) {
	return database.One[Action](ctx, r.DB, "SELECT * FROM ticket_actions WHERE ticket_id=$1 AND id=$2 FOR UPDATE", id, actionID)
}
func (r Repository) AddAction(ctx context.Context, id, details, adminID, kind string) (Action, error) {
	return database.One[Action](ctx, r.DB, "INSERT INTO ticket_actions(ticket_id,details,created_by,kind) VALUES ($1,$2,$3,$4) RETURNING *", id, details, adminID, kind)
}
func (r Repository) Progress(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "UPDATE tickets SET status='in_progress',updated_at=clock_timestamp() WHERE id=$1 AND status='open'", id)
	return err
}
func (r Repository) Resolve(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "UPDATE tickets SET status='resolved',resolved_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1", id)
	return err
}
func (r Repository) EditAction(ctx context.Context, id, actionID, details, adminID string) (Action, error) {
	return database.One[Action](ctx, r.DB, "UPDATE ticket_actions SET details=$3,updated_by=$4,updated_at=clock_timestamp() WHERE ticket_id=$1 AND id=$2 RETURNING *", id, actionID, details, adminID)
}
func (r Repository) DeleteAction(ctx context.Context, id, actionID string) error {
	_, err := r.DB.Exec(ctx, "DELETE FROM ticket_actions WHERE ticket_id=$1 AND id=$2", id, actionID)
	return err
}
