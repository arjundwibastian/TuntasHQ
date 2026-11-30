package usecase

import (
	"context"
	"fmt"
	"strings"

	"tuntashq/internal/domain"
)

type TicketFilter struct {
	Page              Page
	Status            domain.Status
	Query, Department string
}
type TicketList struct {
	Items       []domain.Ticket
	Total       int64
	Departments []string
	HasMore     bool
}
type TicketDetail struct {
	Ticket  domain.Ticket
	Actions []domain.Action
}
type ActionInput struct {
	Actor                       domain.Actor
	TicketID, ActionID, Details string
}
type ActionOperation string

const (
	Add     ActionOperation = "add"
	Resolve ActionOperation = "resolve"
	Edit    ActionOperation = "edit"
	Remove  ActionOperation = "remove"
)

type ActionMutation struct {
	Status domain.Status
	Kind   string
}
type TicketReader interface {
	SearchTickets(context.Context, TicketFilter, bool) (TicketList, error)
	ReadPortalTicket(context.Context, string) (domain.Ticket, error)
}
type TicketRepository interface {
	TicketReader
	ReadAdminTicket(context.Context, string) (TicketDetail, error)
	MutateAction(context.Context, ActionInput, ActionOperation, func(domain.Status, string) (ActionMutation, error)) (domain.Action, error)
}
type Tickets struct{ repo TicketRepository }

func NewTickets(repo TicketRepository) *Tickets { return &Tickets{repo: repo} }
func (s *Tickets) List(ctx context.Context, actor domain.Actor, f TicketFilter, portal bool) (TicketList, error) {
	role := domain.AdminRole
	if portal {
		role = domain.ReporterRole
	}
	if err := requireRole(actor, role); err != nil {
		return TicketList{}, err
	}
	f.Query = strings.TrimSpace(f.Query)
	f.Department = strings.TrimSpace(f.Department)
	if !f.Page.Valid() || !ValidStatus(f.Status) {
		return TicketList{}, domain.Invalid
	}
	for _, value := range []string{f.Query, f.Department} {
		if value != "" {
			if _, ok := clean(value, 200); !ok {
				return TicketList{}, domain.Invalid
			}
		}
	}
	items, err := s.repo.SearchTickets(ctx, f, portal)
	items.HasMore = len(items.Items) > f.Page.Limit
	if items.HasMore {
		items.Items = items.Items[:f.Page.Limit]
	}
	return items, err
}
func (s *Tickets) PortalDetail(ctx context.Context, actor domain.Actor, id string) (domain.Ticket, error) {
	if err := requireResource(actor, domain.ReporterRole, id); err != nil {
		return domain.Ticket{}, err
	}
	return s.repo.ReadPortalTicket(ctx, id)
}
func (s *Tickets) AdminDetail(ctx context.Context, actor domain.Actor, id string) (TicketDetail, error) {
	if err := requireResource(actor, domain.AdminRole, id); err != nil {
		return TicketDetail{}, err
	}
	return s.repo.ReadAdminTicket(ctx, id)
}
func (s *Tickets) Action(ctx context.Context, in ActionInput, op ActionOperation) (domain.Action, error) {
	if err := requireResource(in.Actor, domain.AdminRole, in.TicketID); err != nil {
		return domain.Action{}, err
	}
	if (op == Edit || op == Remove) && !ValidID(in.ActionID) {
		return domain.Action{}, domain.Invalid
	}
	if op != Remove {
		var ok bool
		in.Details, ok = clean(in.Details, 4000)
		if !ok {
			return domain.Action{}, fmt.Errorf("%w: action details must contain 1 to 4000 characters", domain.Invalid)
		}
	}
	return s.repo.MutateAction(ctx, in, op, func(status domain.Status, kind string) (ActionMutation, error) {
		switch op {
		case Add, Resolve:
			if status == domain.Resolved {
				return ActionMutation{}, fmt.Errorf("%w: ticket is already resolved", domain.Conflict)
			}
			if op == Resolve {
				return ActionMutation{Status: domain.Resolved, Kind: "final"}, nil
			}
			return ActionMutation{Status: domain.InProgress, Kind: "ordinary"}, nil
		case Remove:
			if kind == "final" {
				return ActionMutation{}, fmt.Errorf("%w: final action cannot be deleted", domain.Conflict)
			}
		case Edit:
		default:
			return ActionMutation{}, domain.Invalid
		}
		return ActionMutation{}, nil
	})
}
