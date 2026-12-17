package handler

import (
	"context"
	"net/http"

	"tuntashq/internal/domain"
	"tuntashq/internal/dto"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

type TicketUseCase interface {
	List(context.Context, domain.Actor, usecase.TicketFilter, bool) (usecase.TicketList, error)
	PortalDetail(context.Context, domain.Actor, string) (domain.Ticket, error)
	PortalSubmit(context.Context, domain.Actor, string, string, string) (domain.Ticket, bool, error)
	AdminDetail(context.Context, domain.Actor, string) (usecase.TicketDetail, error)
	Update(context.Context, domain.Actor, string, usecase.TicketFields) (domain.Ticket, error)
	Delete(context.Context, domain.Actor, string) error
	Action(context.Context, usecase.ActionInput, usecase.ActionOperation) (domain.Action, error)
}
type TicketHandler struct {
	tickets TicketUseCase
	fail    middleware.WriteError
}

func NewTickets(tickets TicketUseCase, fail middleware.WriteError) *TicketHandler {
	return &TicketHandler{tickets: tickets, fail: fail}
}
func ticket(t domain.Ticket) dto.Ticket {
	return dto.Ticket{ID: t.ID, Reference: t.Reference, Department: t.Department, Problem: t.Problem, Location: t.Location, Status: string(t.Status), Source: string(t.Source), CreatedAt: timestamp(t.CreatedAt), UpdatedAt: timestamp(t.UpdatedAt), ResolvedAt: optionalTime(t.ResolvedAt)}
}
func action(a domain.Action) dto.Action {
	return dto.Action{ID: a.ID, TicketID: a.TicketID, Kind: a.Kind, Details: a.Details, CreatedBy: a.CreatedBy, CreatedAt: timestamp(a.CreatedAt), UpdatedBy: a.UpdatedBy, UpdatedAt: optionalTime(a.UpdatedAt)}
}
func (h *TicketHandler) PortalList(w http.ResponseWriter, r *http.Request) { h.list(w, r, true) }
func (h *TicketHandler) AdminList(w http.ResponseWriter, r *http.Request)  { h.list(w, r, false) }
func (h *TicketHandler) list(w http.ResponseWriter, r *http.Request, portal bool) {
	query := r.URL.Query()
	p, err := queryPage(query)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	filter := usecase.TicketFilter{Page: p, Status: domain.Status(query.Get("status")), Query: query.Get("q"), Department: query.Get("department")}
	result, err := h.tickets.List(r.Context(), middleware.Actor(r), filter, portal)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	meta := pagination(p, result.HasMore)
	if portal {
		items := make([]dto.Ticket, 0, len(result.Items))
		for _, t := range result.Items {
			items = append(items, ticket(t))
		}
		departments := append([]string{}, result.Departments...)
		JSON(w, 200, dto.PortalList{Data: items, Meta: dto.PortalMeta{Meta: meta, Total: result.Total, Departments: departments}})
		return
	}
	items := make([]dto.AdminTicket, 0, len(result.Items))
	for _, t := range result.Items {
		items = append(items, dto.AdminTicket{Ticket: ticket(t), ReporterID: t.ReporterID})
	}
	JSON(w, 200, dto.List[dto.AdminTicket]{Data: items, Meta: meta})
}
func (h *TicketHandler) PortalDetail(w http.ResponseWriter, r *http.Request) {
	result, err := h.tickets.PortalDetail(r.Context(), middleware.Actor(r), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	Resource(w, 200, ticket(result))
}
func (h *TicketHandler) PortalSubmit(w http.ResponseWriter, r *http.Request) {
	var req dto.TicketRequest
	if err := decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	if req.Problem == nil || req.Location == nil || len(r.Header.Values("Idempotency-Key")) > 1 {
		h.fail(w, r, domain.Invalid)
		return
	}
	result, created, err := h.tickets.PortalSubmit(r.Context(), middleware.Actor(r), *req.Problem, *req.Location, r.Header.Get("Idempotency-Key"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	w.Header().Set("Location", "/api/portal/tickets/"+result.ID)
	Resource(w, status, ticket(result))
}
func (h *TicketHandler) AdminUpdate(w http.ResponseWriter, r *http.Request) {
	var req dto.TicketRequest
	if err := decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	fields := usecase.TicketFields{Problem: req.Problem, Location: req.Location}
	result, err := h.tickets.Update(r.Context(), middleware.Actor(r), r.PathValue("id"), fields)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	Resource(w, http.StatusOK, dto.AdminTicket{Ticket: ticket(result), ReporterID: result.ReporterID})
}
func (h *TicketHandler) AdminDelete(w http.ResponseWriter, r *http.Request) {
	if err := h.tickets.Delete(r.Context(), middleware.Actor(r), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
func (h *TicketHandler) AdminDetail(w http.ResponseWriter, r *http.Request) {
	result, err := h.tickets.AdminDetail(r.Context(), middleware.Actor(r), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	actions := make([]dto.Action, 0, len(result.Actions))
	for _, value := range result.Actions {
		actions = append(actions, action(value))
	}
	Resource(w, 200, dto.TicketDetail{AdminTicket: dto.AdminTicket{Ticket: ticket(result.Ticket), ReporterID: result.Ticket.ReporterID}, Actions: actions})
}
func (h *TicketHandler) Mutate(op usecase.ActionOperation, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req dto.ActionRequest
		if op != usecase.Remove {
			if err := decode(w, r, &req); err != nil {
				h.fail(w, r, err)
				return
			}
		}
		result, err := h.tickets.Action(r.Context(), usecase.ActionInput{Actor: middleware.Actor(r), TicketID: r.PathValue("id"), ActionID: r.PathValue("actionId"), Details: req.Details}, op)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if status == 204 {
			w.WriteHeader(status)
			return
		}
		Resource(w, status, action(result))
	}
}
