package outbox

import (
	"context"
	"strconv"
	"time"

	"tuntashq/internal/database"
)

type Target struct{ ReporterID, Phone, BindingID string }
type Guard struct {
	SessionID, TicketID, State *string
	Revision                   *int
}
type Message struct {
	ID               string             `db:"id"`
	ReporterID       *string            `db:"reporter_id"`
	BoundPhone       string             `db:"bound_phone"`
	BindingID        string             `db:"binding_id"`
	SessionID        *string            `db:"session_id"`
	TicketID         *string            `db:"ticket_id"`
	Purpose          string             `db:"purpose"`
	ExpectedState    *string            `db:"expected_state"`
	ExpectedRevision *int               `db:"expected_revision"`
	Body             string             `db:"body"`
	Attempts         int                `db:"attempts"`
	ClaimID          *string            `db:"claim_id"`
	CreatedAt        database.Timestamp `db:"created_at"`
}
type Delivery struct {
	ID, Status string
	At         time.Time
}
type Repository struct{ DB database.Queryer }

func SplitMessage(text string) []string {
	parts := []string{}
	part := []rune{}
	units := 0
	for _, r := range text {
		size := 1
		if r > 0xffff {
			size = 2
		}
		if units+size > 4000 {
			parts = append(parts, string(part))
			part = nil
			units = 0
		}
		part = append(part, r)
		units += size
	}
	if len(part) > 0 {
		parts = append(parts, string(part))
	}
	return parts
}
func (r Repository) Enqueue(ctx context.Context, target Target, purpose, body, key string, guard Guard) error {
	for part, text := range SplitMessage(body) {
		if _, err := r.DB.Exec(ctx, `INSERT INTO outgoing_messages(dedupe_key,reporter_id,bound_phone,binding_id,session_id,ticket_id,purpose,expected_state,expected_revision,body,part,group_key)
 VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12) ON CONFLICT(dedupe_key) DO NOTHING`, key+":"+strconv.Itoa(part), target.ReporterID, target.Phone, target.BindingID, guard.SessionID, guard.TicketID, purpose, guard.State, guard.Revision, text, part, key); err != nil {
			return err
		}
	}
	return nil
}
func (r Repository) CancelReporter(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "UPDATE outgoing_messages SET state='cancelled',updated_at=clock_timestamp() WHERE reporter_id=$1 AND state IN ('pending','claimed')", id)
	return err
}
func (r Repository) CancelDraft(ctx context.Context, id string) error {
	_, err := r.DB.Exec(ctx, "UPDATE outgoing_messages SET state='cancelled',updated_at=clock_timestamp() WHERE session_id=$1 AND purpose<>'acknowledgment' AND state IN ('pending','claimed')", id)
	return err
}

const columns = "o.id,o.reporter_id,o.bound_phone,o.binding_id,o.session_id,o.ticket_id,o.purpose,o.expected_state,o.expected_revision,o.body,o.attempts,o.claim_id,o.created_at"

func (r Repository) Claim(ctx context.Context) (Message, error) {
	return database.One[Message](ctx, r.DB, `WITH candidate AS (
 SELECT o.id FROM outgoing_messages o WHERE o.state='pending' AND o.available_at<=clock_timestamp()
 AND NOT EXISTS(SELECT 1 FROM outgoing_messages earlier WHERE earlier.group_key=o.group_key AND earlier.part<o.part AND earlier.state<>'accepted')
 ORDER BY o.created_at,o.part,o.id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE outgoing_messages o SET state='claimed',claim_id=$1,claimed_at=clock_timestamp(),attempts=attempts+1,updated_at=clock_timestamp()
 FROM candidate WHERE o.id=candidate.id RETURNING `+columns, database.UUID())
}
func (r Repository) BeginDispatch(ctx context.Context, job Message) (bool, error) {
	tag, err := r.DB.Exec(ctx, "UPDATE outgoing_messages SET state='sending',claimed_at=clock_timestamp(),updated_at=clock_timestamp() WHERE id=$1 AND claim_id=$2 AND state='claimed'", job.ID, job.ClaimID)
	return tag.RowsAffected() == 1, err
}
func (r Repository) Finish(ctx context.Context, job Message, state string, reason, providerID *string) error {
	delay := 300
	if job.Attempts < 9 {
		delay = 1 << job.Attempts
		if delay > 300 {
			delay = 300
		}
	}
	_, err := r.DB.Exec(ctx, `UPDATE outgoing_messages SET state=$3,last_error=$4,provider_message_id=$5,available_at=clock_timestamp()+($6*interval '1 second'),updated_at=clock_timestamp()
 WHERE id=$1 AND claim_id=$2 AND state IN ('claimed','sending')`, job.ID, job.ClaimID, state, reason, providerID, delay)
	return err
}
func (r Repository) Recover(ctx context.Context) (int64, error) {
	if _, err := r.DB.Exec(ctx, "UPDATE outgoing_messages SET state='pending',claim_id=NULL,claimed_at=NULL,updated_at=clock_timestamp() WHERE state='claimed' AND claimed_at<clock_timestamp()-interval '1 minute'"); err != nil {
		return 0, err
	}
	tag, err := r.DB.Exec(ctx, "UPDATE outgoing_messages SET state='ambiguous',last_error='abandoned_dispatch_claim',updated_at=clock_timestamp() WHERE state='sending' AND claimed_at<clock_timestamp()-interval '1 minute'")
	if err != nil {
		return 0, err
	}
	_, err = r.DB.Exec(ctx, "UPDATE outgoing_messages o SET state='cancelled',last_error='earlier_part_unsent',updated_at=clock_timestamp() WHERE state='pending' AND EXISTS(SELECT 1 FROM outgoing_messages earlier WHERE earlier.group_key=o.group_key AND earlier.part<o.part AND earlier.state IN ('cancelled','failed','ambiguous'))")
	return tag.RowsAffected(), err
}
func (r Repository) Delivery(ctx context.Context, update Delivery) error {
	_, err := r.DB.Exec(ctx, `UPDATE outgoing_messages SET delivery_status=$2,delivery_status_at=$3,updated_at=clock_timestamp()
 WHERE provider_message_id=$1 AND (delivery_status_at IS NULL OR delivery_status_at<$3)
 AND (delivery_status IS NULL OR CASE $2 WHEN 'read' THEN 3 WHEN 'delivered' THEN 2 ELSE 1 END>=CASE delivery_status WHEN 'read' THEN 3 WHEN 'delivered' THEN 2 ELSE 1 END)`, update.ID, update.Status, update.At)
	return err
}
