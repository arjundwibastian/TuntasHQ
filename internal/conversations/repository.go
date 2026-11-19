package conversations

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"tuntashq/internal/database"
	"tuntashq/internal/reporters"
)

type Content struct {
	Kind string
	Text string
}
type Incoming struct {
	ID, Phone              string
	ProviderAt, ReceivedAt time.Time
	Content                Content
}
type Session struct {
	ID                string    `db:"id"`
	ReporterID        *string   `db:"reporter_id"`
	BoundPhone        string    `db:"bound_phone"`
	BindingID         string    `db:"binding_id"`
	State             string    `db:"state"`
	Problem           *string   `db:"problem"`
	Location          *string   `db:"location"`
	LastUserMessageAt time.Time `db:"last_user_message_at"`
	ExpiresAt         time.Time `db:"expires_at"`
	Revision          int       `db:"revision"`
	TerminalReason    *string   `db:"terminal_reason"`
}

func (s Session) Active() bool { return s.State == "waiting_problem" || s.State == "waiting_location" }

type Candidate struct {
	ID         string `db:"id"`
	ReporterID string `db:"reporter_id"`
	Revision   int    `db:"revision"`
}
type Repository struct{ DB database.Queryer }

const sessionColumns = "id,reporter_id,bound_phone,binding_id,state,problem,location,last_user_message_at,expires_at,revision,terminal_reason"

func (r Repository) RecordEvent(ctx context.Context, message Incoming) (bool, error) {
	tag, err := r.DB.Exec(ctx, "INSERT INTO incoming_events(provider_message_id,provider_at,received_at,outcome) VALUES ($1,$2,$3,'received') ON CONFLICT DO NOTHING", message.ID, message.ProviderAt, message.ReceivedAt)
	return tag.RowsAffected() == 1, err
}
func (r Repository) FinishEvent(ctx context.Context, id string, reporterID, sessionID *string, at time.Time, outcome string) error {
	_, err := r.DB.Exec(ctx, "UPDATE incoming_events SET reporter_id=$2,session_id=$3,admitted_at=$4,outcome=$5 WHERE provider_message_id=$1", id, reporterID, sessionID, at, outcome)
	return err
}
func optional(s Session, err error) (*Session, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &s, nil
}
func (r Repository) Latest(ctx context.Context, reporterID string) (*Session, error) {
	s, err := database.One[Session](ctx, r.DB, "SELECT "+sessionColumns+" FROM reporting_sessions WHERE reporter_id=$1 ORDER BY generation DESC LIMIT 1 FOR UPDATE", reporterID)
	return optional(s, err)
}
func (r Repository) Find(ctx context.Context, id string) (*Session, error) {
	s, err := database.One[Session](ctx, r.DB, "SELECT "+sessionColumns+" FROM reporting_sessions WHERE id=$1 FOR UPDATE", id)
	return optional(s, err)
}
func (r Repository) LatestProviderTime(ctx context.Context, id string) (*time.Time, error) {
	var latest *time.Time
	err := r.DB.QueryRow(ctx, "SELECT max(provider_at) FROM incoming_events WHERE reporter_id=$1", id).Scan(&latest)
	return latest, err
}
func (r Repository) Start(ctx context.Context, reporter reporters.Reporter, providerAt time.Time) (*Session, error) {
	s, err := database.One[Session](ctx, r.DB, `INSERT INTO reporting_sessions(reporter_id,bound_phone,binding_id,state,last_user_message_at,expires_at)
 VALUES ($1,$2,$3,'waiting_problem',$4,$4::timestamptz+interval '10 minutes') RETURNING `+sessionColumns, reporter.ID, reporter.Phone, reporter.BindingID, providerAt)
	return optional(s, err)
}
func (r Repository) Save(ctx context.Context, s *Session) error {
	_, err := r.DB.Exec(ctx, `UPDATE reporting_sessions SET state=$2,problem=$3,location=$4,last_user_message_at=$5,expires_at=$6,revision=$7,terminal_reason=$8,updated_at=clock_timestamp() WHERE id=$1`, s.ID, s.State, s.Problem, s.Location, s.LastUserMessageAt, s.ExpiresAt, s.Revision, s.TerminalReason)
	return err
}
func (r Repository) CancelReporter(ctx context.Context, id, reason string) error {
	_, err := r.DB.Exec(ctx, "UPDATE reporting_sessions SET state='cancelled',terminal_reason=$2,revision=revision+1,updated_at=clock_timestamp() WHERE reporter_id=$1 AND state IN ('waiting_problem','waiting_location')", id, reason)
	return err
}
func (r Repository) Due(ctx context.Context) ([]Candidate, error) {
	return database.Many[Candidate](ctx, r.DB, "SELECT id,reporter_id,revision FROM reporting_sessions WHERE state IN ('waiting_problem','waiting_location') AND expires_at<=clock_timestamp() AND reporter_id IS NOT NULL ORDER BY expires_at LIMIT 100")
}
