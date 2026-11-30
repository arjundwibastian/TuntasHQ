package db

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

type conversation struct {
	tx       pgx.Tx
	reporter domain.Reporter
	draft    domain.Draft
	now      time.Time
}

func (s *Store) Admit(ctx context.Context, message domain.Message, apply func(usecase.Conversation) (string, error)) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		// All paths touching an existing draft acquire the reporter lock first.
		r, err := scanReporter(tx.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE phone=$1 FOR UPDATE", message.Phone))
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		tag, err := tx.Exec(ctx, `INSERT INTO incoming_events(provider_message_id,provider_at,received_at,outcome)
   VALUES($1,$2,$3,'ignored') ON CONFLICT DO NOTHING`, message.ID, message.SentAt, message.ReceivedAt)
		if err != nil || tag.RowsAffected() == 0 || !r.Active {
			return err
		}
		var boundAt time.Time
		if err := tx.QueryRow(ctx, "SELECT date_trunc('second',phone_bound_at) FROM reporters WHERE id=$1", r.ID).Scan(&boundAt); err != nil {
			return err
		}
		if message.SentAt.Before(boundAt) {
			return nil
		}
		session, err := lockConversation(ctx, tx, r)
		if err != nil {
			return err
		}
		outcome, err := apply(session)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE incoming_events SET reporter_id=$2,session_id=NULLIF($3,'')::uuid,admitted_at=$4,outcome=$5
   WHERE provider_message_id=$1`, message.ID, r.ID, session.draft.ID, session.now, outcome)
		return err
	})
}
func lockConversation(ctx context.Context, tx pgx.Tx, r domain.Reporter) (*conversation, error) {
	c := &conversation{tx: tx, reporter: r}
	err := tx.QueryRow(ctx, `SELECT id,state,coalesce(problem,''),coalesce(location,''),coalesce(terminal_reason,''),
   last_user_message_at,expires_at,revision FROM reporting_sessions
   WHERE reporter_id=$1 AND binding_id=$2 ORDER BY generation DESC LIMIT 1 FOR UPDATE`, r.ID, r.Binding).
		Scan(&c.draft.ID, &c.draft.State, &c.draft.Problem, &c.draft.Location, &c.draft.Reason, &c.draft.LastMessage, &c.draft.ExpiresAt, &c.draft.Revision)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&c.now)
	return c, err
}
func (c *conversation) Draft() domain.Draft { return c.draft }
func (c *conversation) Clock() time.Time    { return c.now }

func draftWriteError(err error) error {
	var issue *pgconn.PgError
	if errors.As(err, &issue) && (issue.Code == "23514" || issue.Code == "22001") {
		return domain.DraftWriteRejected
	}
	return err
}

func (c *conversation) Save(ctx context.Context, d domain.Draft) (domain.Draft, error) {
	var err error
	if d.ID == "" {
		err = c.tx.QueryRow(ctx, `INSERT INTO reporting_sessions(reporter_id,bound_phone,binding_id,state,last_user_message_at,expires_at)
   VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, c.reporter.ID, c.reporter.Phone, c.reporter.Binding, d.State, d.LastMessage, d.ExpiresAt).Scan(&d.ID)
	} else {
		_, err = c.tx.Exec(ctx, `UPDATE reporting_sessions SET state=$2,problem=NULLIF($3,''),location=NULLIF($4,''),
   terminal_reason=NULLIF($5,''),last_user_message_at=$6,expires_at=$7,revision=$8,updated_at=clock_timestamp()
   WHERE id=$1`, d.ID, d.State, d.Problem, d.Location, d.Reason, d.LastMessage, d.ExpiresAt, d.Revision)
	}
	if err == nil {
		c.draft = d
	}
	return d, draftWriteError(err)
}
func (c *conversation) Submit(ctx context.Context, d domain.Draft) (domain.Ticket, error) {
	if _, err := c.Save(ctx, d); err != nil {
		return domain.Ticket{}, err
	}
	ticket, err := scanTicket(c.tx.QueryRow(ctx, `INSERT INTO tickets(session_id,reporter_id,department_name,problem,location)
  VALUES($1,$2,$3,$4,$5) RETURNING `+ticketColumns, d.ID, c.reporter.ID, c.reporter.Department, d.Problem, d.Location), false)
	return ticket, draftWriteError(err)
}
func (c *conversation) Queue(ctx context.Context, n domain.Notice) error {
	_, err := c.tx.Exec(ctx, `INSERT INTO outgoing_messages(dedupe_key,reporter_id,bound_phone,binding_id,session_id,ticket_id,purpose,expected_state,body,part,group_key)
  VALUES($1,$2,$3,$4,NULLIF($5,'')::uuid,NULLIF($6,'')::uuid,$7,NULLIF($8,''),$9,$10,$11)
  ON CONFLICT (dedupe_key) DO NOTHING`, n.Key, c.reporter.ID, c.reporter.Phone, c.reporter.Binding, n.SessionID, n.TicketID, n.Purpose, n.State, n.Body, n.Part, n.Group)
	return draftWriteError(err)
}
func (c *conversation) Suppress(ctx context.Context, id string) error {
	_, err := c.tx.Exec(ctx, `UPDATE outgoing_messages SET state='cancelled',last_error='draft_terminal',updated_at=clock_timestamp()
  WHERE session_id=$1 AND state IN ('pending','claimed')`, id)
	return err
}
func (s *Store) Due(ctx context.Context, limit int) ([]usecase.DueDraft, error) {
	rows, err := s.pool.Query(ctx, `SELECT id,reporter_id,revision FROM reporting_sessions WHERE state IN ('waiting_problem','waiting_location')
  AND reporter_id IS NOT NULL AND expires_at<=clock_timestamp() ORDER BY expires_at,id LIMIT $1`, limit)
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	var result []usecase.DueDraft
	for rows.Next() {
		var target usecase.DueDraft
		if err := rows.Scan(&target.ID, &target.ReporterID, &target.Revision); err != nil {
			return nil, translate(err)
		}
		result = append(result, target)
	}
	return result, translate(rows.Err())
}
func (s *Store) ExpireLocked(ctx context.Context, target usecase.DueDraft, apply func(usecase.Conversation) error) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		r, err := scanReporter(tx.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE id=$1 FOR UPDATE", target.ReporterID))
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !r.Active) {
			return nil
		}
		if err != nil {
			return err
		}
		session, err := lockConversation(ctx, tx, r)
		if err != nil {
			return err
		}
		return apply(session)
	})
}
func (s *Store) RecordReceipt(ctx context.Context, r domain.Receipt) error {
	_, err := s.pool.Exec(ctx, "SELECT record_whatsapp_delivery($1,$2,$3)", r.ID, r.Status, r.At)
	return translate(err)
}
