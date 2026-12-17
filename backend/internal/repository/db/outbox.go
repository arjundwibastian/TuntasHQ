package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

func (s *Store) ClaimDispatch(ctx context.Context) (domain.Dispatch, error) {
	var job domain.Dispatch
	err := s.pool.QueryRow(ctx, `WITH next AS (
  SELECT o.id FROM outgoing_messages o
  WHERE o.state='pending' AND o.available_at<=clock_timestamp()
    AND NOT EXISTS (SELECT 1 FROM outgoing_messages p WHERE p.group_key=o.group_key AND p.part<o.part AND p.state<>'accepted')
  ORDER BY o.available_at,o.created_at,o.id LIMIT 1 FOR UPDATE SKIP LOCKED
 )
 UPDATE outgoing_messages o SET state='claimed',claim_id=gen_random_uuid(),claimed_at=clock_timestamp(),updated_at=clock_timestamp()
 FROM next WHERE o.id=next.id
 RETURNING o.id,o.claim_id,o.bound_phone,o.body,coalesce(o.reporter_id::text,''),o.binding_id,
 coalesce(o.session_id::text,''),o.purpose,coalesce(o.expected_state,''),o.attempts+1`).
		Scan(&job.ID, &job.Claim, &job.Phone, &job.Body, &job.ReporterID, &job.Binding, &job.SessionID, &job.Purpose, &job.State, &job.Attempts)
	return job, translate(err)
}
func (s *Store) PrepareDispatch(ctx context.Context, job domain.Dispatch, allow func(usecase.DispatchState) bool) (bool, error) {
	ready := false
	err := s.write(ctx, func(tx pgx.Tx) error {
		state := usecase.DispatchState{}
		if job.ReporterID != "" {
			r, err := scanReporter(tx.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE id=$1 FOR UPDATE", job.ReporterID))
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if err == nil {
				c, err := lockConversation(ctx, tx, r)
				if err != nil {
					return err
				}
				state = usecase.DispatchState{Active: r.Active, Phone: r.Phone, Binding: r.Binding, LatestSession: c.draft.ID, DraftState: c.draft.State, ExpiresAt: c.draft.ExpiresAt, Now: c.now}
				if job.Purpose == "acknowledgment" && job.SessionID != c.draft.ID {
					err = tx.QueryRow(ctx, "SELECT state FROM reporting_sessions WHERE id=$1 AND reporter_id=$2 AND binding_id=$3", job.SessionID, r.ID, r.Binding).Scan(&state.DraftState)
					if errors.Is(err, pgx.ErrNoRows) {
						state.DraftState = ""
					} else if err != nil {
						return err
					}
				}
			}
		}
		if job.Purpose == "acknowledgment" {
			var liveTicket bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM tickets WHERE session_id=$1 AND deleted_at IS NULL)", job.SessionID).Scan(&liveTicket); err != nil {
				return err
			}
			if !liveTicket {
				state = usecase.DispatchState{}
			}
		}
		if !allow(state) {
			_, err := tx.Exec(ctx, `UPDATE outgoing_messages SET state='cancelled',last_error='stale',updated_at=clock_timestamp()
    WHERE id=$1 AND claim_id=$2 AND state='claimed'`, job.ID, job.Claim)
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE outgoing_messages SET state='sending',attempts=attempts+1,claimed_at=clock_timestamp(),updated_at=clock_timestamp()
   WHERE id=$1 AND claim_id=$2 AND state='claimed'`, job.ID, job.Claim)
		ready = err == nil && tag.RowsAffected() == 1
		return err
	})
	return ready, err
}
func (s *Store) FinishDispatch(ctx context.Context, job domain.Dispatch, result usecase.DispatchResult) error {
	if result.State == "accepted" {
		var accepted bool
		err := s.pool.QueryRow(ctx, "SELECT accept_whatsapp_dispatch($1,$2,$3,$4)", job.ID, job.Claim, result.ProviderID, 0).Scan(&accepted)
		if err == nil && !accepted {
			return domain.Conflict
		}
		return translate(err)
	}
	tag, err := s.pool.Exec(ctx, `UPDATE outgoing_messages SET state=$3,last_error=$4,available_at=clock_timestamp()+($5::integer*interval '1 second'),
  claim_id=NULL,claimed_at=NULL,updated_at=clock_timestamp() WHERE id=$1 AND claim_id=$2 AND state='sending'`,
		job.ID, job.Claim, result.State, result.Reason, int(result.Delay.Seconds()))
	if err == nil && tag.RowsAffected() != 1 {
		return domain.Conflict
	}
	return translate(err)
}
func (s *Store) RecoverDispatches(ctx context.Context) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE outgoing_messages SET state=CASE WHEN state='claimed' THEN 'pending' ELSE 'ambiguous' END,
   last_error=CASE WHEN state='sending' THEN 'interrupted_dispatch' ELSE NULL END,claim_id=NULL,claimed_at=NULL,updated_at=clock_timestamp()
   WHERE state IN ('claimed','sending') AND claimed_at<clock_timestamp()-interval '60 seconds'`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE outgoing_messages o SET state='cancelled',last_error='earlier_part_unavailable',updated_at=clock_timestamp()
   WHERE o.state='pending' AND EXISTS (SELECT 1 FROM outgoing_messages p WHERE p.group_key=o.group_key
   AND p.part<o.part AND p.state IN ('failed','cancelled','ambiguous'))`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM pending_whatsapp_deliveries WHERE received_at<clock_timestamp()-interval '7 days'"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "DELETE FROM admin_sessions WHERE expires_at<=clock_timestamp()"); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM reporter_sessions WHERE expires_at<=clock_timestamp()")
		return err
	})
}
