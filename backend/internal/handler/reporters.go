package handler

import (
	"context"
	"net/http"
	"net/url"
	"strconv"

	"tuntashq/internal/domain"
	"tuntashq/internal/dto"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

type ReporterUseCase interface {
	List(context.Context, domain.Actor, usecase.Page) (usecase.ReporterList, error)
	Read(context.Context, domain.Actor, string) (domain.Reporter, error)
	Create(context.Context, usecase.ReporterInput) (domain.Reporter, error)
	Update(context.Context, usecase.ReporterInput) (domain.Reporter, error)
	Delete(context.Context, domain.Actor, string) error
}
type ReporterHandler struct {
	reporters ReporterUseCase
	fail      middleware.WriteError
}

func NewReporters(reporters ReporterUseCase, fail middleware.WriteError) *ReporterHandler {
	return &ReporterHandler{reporters: reporters, fail: fail}
}
func queryPage(query url.Values) (usecase.Page, error) {
	p := usecase.Page{Number: 1, Limit: 20}
	for key, target := range map[string]*int{"page": &p.Number, "limit": &p.Limit} {
		if query.Has(key) {
			value, err := strconv.Atoi(query.Get(key))
			if err != nil || len(query[key]) != 1 {
				return p, domain.Invalid
			}
			*target = value
		}
	}
	if !p.Valid() {
		return p, domain.Invalid
	}
	return p, nil
}
func reporter(value domain.Reporter) dto.Reporter {
	return dto.Reporter{ID: value.ID, Department: value.Department, Phone: value.Phone, Username: value.Username, Active: value.Active, CreatedAt: timestamp(value.CreatedAt), UpdatedAt: timestamp(value.UpdatedAt)}
}
func (h *ReporterHandler) List(w http.ResponseWriter, r *http.Request) {
	p, err := queryPage(r.URL.Query())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	result, err := h.reporters.List(r.Context(), middleware.Actor(r), p)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	items := make([]dto.Reporter, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, reporter(item))
	}
	JSON(w, 200, dto.List[dto.Reporter]{Data: items, Meta: pagination(p, result.HasMore)})
}
func (h *ReporterHandler) Read(w http.ResponseWriter, r *http.Request) {
	result, err := h.reporters.Read(r.Context(), middleware.Actor(r), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	Resource(w, 200, reporter(result))
}
func (h *ReporterHandler) Create(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, 201, h.reporters.Create)
}
func (h *ReporterHandler) Update(w http.ResponseWriter, r *http.Request) {
	h.change(w, r, 200, h.reporters.Update)
}
func (h *ReporterHandler) change(w http.ResponseWriter, r *http.Request, status int, apply func(context.Context, usecase.ReporterInput) (domain.Reporter, error)) {
	var req dto.ReporterRequest
	if err := decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	change := usecase.ReporterChange{Department: req.Department, Phone: req.Phone, Username: req.Username, Password: req.Password, Active: req.Active}
	result, err := apply(r.Context(), usecase.ReporterInput{Actor: middleware.Actor(r), ID: r.PathValue("id"), Change: change})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	Resource(w, status, reporter(result))
}
func (h *ReporterHandler) Delete(w http.ResponseWriter, r *http.Request) {
	if err := h.reporters.Delete(r.Context(), middleware.Actor(r), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
