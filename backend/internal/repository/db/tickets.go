package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

const ticketColumns = "id,reference,department_name,problem,location,status,created_at,updated_at,resolved_at"
const actionColumns = "id,ticket_id,kind,details,created_by,created_at,updated_by,updated_at"
const ticketFilters = ` WHERE ($1='' OR status=$1) AND ($2='' OR department_name=$2)
 AND ($3='' OR strpos(lower(reference),lower($3))>0 OR strpos(lower(problem),lower($3))>0)`

func scanTicket(row scanner, admin bool) (domain.Ticket, error) {
	var t domain.Ticket
	fields := []any{&t.ID, &t.Reference, &t.Department, &t.Problem, &t.Location, &t.Status, &t.CreatedAt, &t.UpdatedAt, &t.ResolvedAt}
	if admin {
		fields = append(fields, &t.ReporterID)
	}
	err := row.Scan(fields...)
	return t, err
}
func scanAction(row scanner) (domain.Action, error) {
	var a domain.Action
	err := row.Scan(&a.ID, &a.TicketID, &a.Kind, &a.Details, &a.CreatedBy, &a.CreatedAt, &a.UpdatedBy, &a.UpdatedAt)
	return a, err
}
func (s *Store) SearchTickets(ctx context.Context, f usecase.TicketFilter, portal bool) (usecase.TicketList, error) {
	var result usecase.TicketList
	err := s.snapshot(ctx, func(tx pgx.Tx) error {
		columns := ticketColumns
		if !portal {
			columns += ",reporter_id"
		}
		rows, err := tx.Query(ctx, "SELECT "+columns+" FROM tickets"+ticketFilters+" ORDER BY created_at DESC,id DESC LIMIT $4 OFFSET $5", f.Status, f.Department, f.Query, f.Page.Limit+1, f.Page.Offset())
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			t, err := scanTicket(rows, !portal)
			if err != nil {
				return err
			}
			result.Items = append(result.Items, t)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if !portal {
			return nil
		}
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM tickets"+ticketFilters, f.Status, f.Department, f.Query).Scan(&result.Total); err != nil {
			return err
		}
		options, err := tx.Query(ctx, "SELECT DISTINCT department_name FROM tickets ORDER BY department_name")
		if err != nil {
			return err
		}
		defer options.Close()
		for options.Next() {
			var name string
			if err := options.Scan(&name); err != nil {
				return err
			}
			result.Departments = append(result.Departments, name)
		}
		return options.Err()
	})
	return result, err
}
func (s *Store) ReadPortalTicket(ctx context.Context, id string) (domain.Ticket, error) {
	t, err := scanTicket(s.pool.QueryRow(ctx, "SELECT "+ticketColumns+" FROM tickets WHERE id=$1", id), false)
	return t, translate(err)
}
func (s *Store) ReadAdminTicket(ctx context.Context, id string) (usecase.TicketDetail, error) {
	var result usecase.TicketDetail
	err := s.snapshot(ctx, func(tx pgx.Tx) error {
		t, err := scanTicket(tx.QueryRow(ctx, "SELECT "+ticketColumns+",reporter_id FROM tickets WHERE id=$1", id), true)
		if err != nil {
			return err
		}
		result.Ticket = t
		rows, err := tx.Query(ctx, "SELECT "+actionColumns+" FROM ticket_actions WHERE ticket_id=$1 ORDER BY created_at,id", id)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			a, err := scanAction(rows)
			if err != nil {
				return err
			}
			result.Actions = append(result.Actions, a)
		}
		return rows.Err()
	})
	return result, err
}
func (s *Store) MutateAction(ctx context.Context, in usecase.ActionInput, op usecase.ActionOperation, decide func(domain.Status, string) (usecase.ActionMutation, error)) (domain.Action, error) {
	var result domain.Action
	err := s.write(ctx, func(tx pgx.Tx) error {
		var status domain.Status
		if err := tx.QueryRow(ctx, "SELECT status FROM tickets WHERE id=$1 FOR UPDATE", in.TicketID).Scan(&status); err != nil {
			return err
		}
		var kind string
		if op == usecase.Edit || op == usecase.Remove {
			if err := tx.QueryRow(ctx, "SELECT kind FROM ticket_actions WHERE ticket_id=$1 AND id=$2 FOR UPDATE", in.TicketID, in.ActionID).Scan(&kind); err != nil {
				return err
			}
		}
		mutation, err := decide(status, kind)
		if err != nil {
			return err
		}
		switch op {
		case usecase.Add, usecase.Resolve:
			result, err = scanAction(tx.QueryRow(ctx, `INSERT INTO ticket_actions(ticket_id,kind,details,created_by)
    VALUES($1,$2,$3,$4) RETURNING `+actionColumns, in.TicketID, mutation.Kind, in.Details, in.Actor.ID))
			if err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE tickets SET status=$2,updated_at=clock_timestamp(),
    resolved_at=CASE WHEN $2='resolved' THEN clock_timestamp() ELSE NULL END WHERE id=$1`, in.TicketID, mutation.Status)
		case usecase.Edit:
			result, err = scanAction(tx.QueryRow(ctx, `UPDATE ticket_actions SET details=$3,updated_by=$4,updated_at=clock_timestamp()
    WHERE ticket_id=$1 AND id=$2 RETURNING `+actionColumns, in.TicketID, in.ActionID, in.Details, in.Actor.ID))
		case usecase.Remove:
			_, err = tx.Exec(ctx, "DELETE FROM ticket_actions WHERE ticket_id=$1 AND id=$2", in.TicketID, in.ActionID)
		}
		return err
	})
	return result, err
}
