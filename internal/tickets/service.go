package tickets

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/validate"
)

type Service struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Service { return &Service{pool} }
func (s *Service) List(ctx context.Context, input Query) ([]Ticket, error) {
	return (Repository{s.pool}).List(ctx, input)
}
func (s *Service) Get(ctx context.Context, id string) (Detail, error) {
	var result Detail
	err := database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		ticket, err := requireTicket(ctx, repo, id)
		if err != nil {
			return err
		}
		actions, err := repo.Actions(ctx, id)
		result = Detail{ticket, actions}
		return err
	})
	return result, err
}
func (s *Service) AddAction(ctx context.Context, id, details, adminID string) (Action, error) {
	return s.createAction(ctx, id, details, adminID, false)
}
func (s *Service) Resolve(ctx context.Context, id, details, adminID string) (Action, error) {
	return s.createAction(ctx, id, details, adminID, true)
}
func (s *Service) createAction(ctx context.Context, id, details, adminID string, final bool) (Action, error) {
	var result Action
	details, err := validate.Text(details, 4000)
	if err != nil {
		return result, fault.Invalid("details")
	}
	err = database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		ticket, err := requireTicket(ctx, repo, id)
		if err != nil {
			return err
		}
		if ticket.Status == "resolved" {
			return fault.New(409, "TICKET_RESOLVED", "Ticket is already resolved")
		}
		kind := "ordinary"
		if final {
			kind = "final"
		}
		result, err = repo.AddAction(ctx, id, details, adminID, kind)
		if err != nil {
			return err
		}
		if final {
			return repo.Resolve(ctx, id)
		}
		return repo.Progress(ctx, id)
	})
	return result, err
}
func (s *Service) EditAction(ctx context.Context, id, actionID, details, adminID string) (Action, error) {
	var result Action
	details, err := validate.Text(details, 4000)
	if err != nil {
		return result, fault.Invalid("details")
	}
	err = database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		if _, err := requireTicket(ctx, repo, id); err != nil {
			return err
		}
		if _, err := requireAction(ctx, repo, id, actionID); err != nil {
			return err
		}
		var err error
		result, err = repo.EditAction(ctx, id, actionID, details, adminID)
		return err
	})
	return result, err
}
func (s *Service) DeleteAction(ctx context.Context, id, actionID string) error {
	return database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		if _, err := requireTicket(ctx, repo, id); err != nil {
			return err
		}
		action, err := requireAction(ctx, repo, id, actionID)
		if err != nil {
			return err
		}
		if action.Kind == "final" {
			return fault.New(409, "FINAL_ACTION_PROTECTED", "Final action cannot be deleted")
		}
		return repo.DeleteAction(ctx, id, actionID)
	})
}
func requireTicket(ctx context.Context, repo Repository, id string) (Ticket, error) {
	ticket, err := repo.Find(ctx, id, true)
	if errors.Is(err, pgx.ErrNoRows) {
		return ticket, fault.New(404, "TICKET_NOT_FOUND", "Ticket not found")
	}
	return ticket, err
}
func requireAction(ctx context.Context, repo Repository, id, actionID string) (Action, error) {
	action, err := repo.Action(ctx, id, actionID)
	if errors.Is(err, pgx.ErrNoRows) {
		return action, fault.New(404, "ACTION_NOT_FOUND", "Action not found on this ticket")
	}
	return action, err
}
