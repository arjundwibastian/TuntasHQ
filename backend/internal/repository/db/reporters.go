package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

const publicReporter = "id,department_name,coalesce(phone,''),active,username,binding_id,created_at,updated_at"

func scanReporter(row scanner) (domain.Reporter, error) {
	var r domain.Reporter
	err := row.Scan(&r.ID, &r.Department, &r.Phone, &r.Active, &r.Username, &r.Binding, &r.CreatedAt, &r.UpdatedAt)
	return r, err
}
func (s *Store) InsertReporter(ctx context.Context, c usecase.ReporterChange) (domain.Reporter, error) {
	r, err := scanReporter(s.pool.QueryRow(ctx, `INSERT INTO reporters(department_name,phone,active,username,password_hash)
  VALUES($1,NULLIF($2,''),$3,$4,$5) RETURNING `+publicReporter, c.Department, c.Phone, c.Active, c.Username, c.Hash))
	return r, translate(err)
}
func (s *Store) ReadReporter(ctx context.Context, id string) (domain.Reporter, error) {
	r, err := scanReporter(s.pool.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE id=$1", id))
	return r, translate(err)
}
func (s *Store) ListReporters(ctx context.Context, p usecase.Page) ([]domain.Reporter, error) {
	rows, err := s.pool.Query(ctx, "SELECT "+publicReporter+" FROM reporters ORDER BY created_at DESC,id DESC LIMIT $1 OFFSET $2", p.Limit+1, p.Offset())
	if err != nil {
		return nil, translate(err)
	}
	defer rows.Close()
	var list []domain.Reporter
	for rows.Next() {
		r, err := scanReporter(rows)
		if err != nil {
			return nil, translate(err)
		}
		list = append(list, r)
	}
	return list, translate(rows.Err())
}
func (s *Store) UpdateReporter(ctx context.Context, id string, c usecase.ReporterChange) (domain.Reporter, error) {
	var result domain.Reporter
	err := s.write(ctx, func(tx pgx.Tx) error {
		old, err := scanReporter(tx.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE id=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		if old.Username == nil && (c.Username == nil) != (c.Hash == nil) {
			return fmt.Errorf("%w: first provisioning requires username and password", domain.Invalid)
		}
		phoneChanged := c.Phone != nil && *c.Phone != old.Phone
		activeChanged := c.Active != nil && *c.Active != old.Active
		if phoneChanged || activeChanged {
			if err := cancelReporterWork(ctx, tx, id); err != nil {
				return err
			}
		}
		usernameChanged := c.Username != nil && (old.Username == nil || *c.Username != *old.Username)
		if c.Hash != nil || usernameChanged || (activeChanged && !*c.Active) {
			if _, err = tx.Exec(ctx, "DELETE FROM reporter_sessions WHERE reporter_id=$1", id); err != nil {
				return err
			}
		}
		result, err = scanReporter(tx.QueryRow(ctx, `UPDATE reporters SET department_name=coalesce($2,department_name),
   phone=CASE WHEN $3::text IS NULL THEN phone ELSE NULLIF($3,'') END,
   active=coalesce($4,active),username=coalesce($5,username),password_hash=coalesce($6,password_hash),
   binding_id=CASE WHEN $7 THEN gen_random_uuid() ELSE binding_id END,
   phone_bound_at=CASE WHEN $7 THEN clock_timestamp() ELSE phone_bound_at END,
   updated_at=clock_timestamp() WHERE id=$1 RETURNING `+publicReporter, id, c.Department, c.Phone, c.Active, c.Username, c.Hash, phoneChanged || activeChanged))
		return err
	})
	return result, err
}
func (s *Store) DeleteReporter(ctx context.Context, id string) error {
	return s.write(ctx, func(tx pgx.Tx) error {
		if _, err := scanReporter(tx.QueryRow(ctx, "SELECT "+publicReporter+" FROM reporters WHERE id=$1 FOR UPDATE", id)); err != nil {
			return err
		}
		if err := cancelReporterWork(ctx, tx, id); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, "DELETE FROM reporters WHERE id=$1", id)
		return err
	})
}
func cancelReporterWork(ctx context.Context, tx pgx.Tx, id string) error {
	if _, err := tx.Exec(ctx, `UPDATE reporting_sessions SET state='cancelled',terminal_reason='binding_changed', revision=revision+1,updated_at=clock_timestamp()
  WHERE reporter_id=$1 AND state IN ('waiting_problem','waiting_location')`, id); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `UPDATE outgoing_messages SET state='cancelled',last_error='binding_changed',updated_at=clock_timestamp()
  WHERE reporter_id=$1 AND state IN ('pending','claimed')`, id)
	return err
}
