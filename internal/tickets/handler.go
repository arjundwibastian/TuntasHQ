package tickets

import (
	"log/slog"
	"net/http"

	"tuntashq/internal/fault"
	"tuntashq/internal/httpx"
	"tuntashq/internal/validate"
)

func actionDetails(w http.ResponseWriter, r *http.Request) (string, error) {
	object, err := httpx.Decode(w, r, "details")
	if err != nil {
		return "", err
	}
	value, err := object.String("details", true)
	if err != nil {
		return "", err
	}
	result, err := validate.Text(*value, 4000)
	if err != nil {
		return "", fault.Invalid("details")
	}
	return result, nil
}
func Register(mux *http.ServeMux, service *Service, logger *slog.Logger) {
	mux.HandleFunc("GET /api/tickets", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		page, err := validate.Pagination(r.URL.Query())
		if err != nil {
			return err
		}
		status, err := httpx.QueryString(r.URL.Query(), "status")
		if err != nil {
			return err
		}
		if status != nil && !validate.Status(*status) {
			return fault.Invalid("status")
		}
		rows, err := service.List(r.Context(), Query{page, status})
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, struct {
			Data []Ticket `json:"data"`
			validate.Page
		}{rows, page})
	}, logger))
	mux.HandleFunc("GET /api/tickets/{id}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		result, err := service.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, result)
	}, logger))
	create := func(final bool) http.HandlerFunc {
		return httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
			if err := validate.ID(r.PathValue("id")); err != nil {
				return err
			}
			details, err := actionDetails(w, r)
			if err != nil {
				return err
			}
			var result Action
			if final {
				result, err = service.Resolve(r.Context(), r.PathValue("id"), details, httpx.Actor(r))
			} else {
				result, err = service.AddAction(r.Context(), r.PathValue("id"), details, httpx.Actor(r))
			}
			if err != nil {
				return err
			}
			return httpx.JSON(w, 201, result)
		}, logger)
	}
	mux.HandleFunc("POST /api/tickets/{id}/actions", create(false))
	mux.HandleFunc("POST /api/tickets/{id}/resolve", create(true))
	mux.HandleFunc("PATCH /api/tickets/{id}/actions/{actionId}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		if err := validate.ID(r.PathValue("actionId")); err != nil {
			return err
		}
		details, err := actionDetails(w, r)
		if err != nil {
			return err
		}
		result, err := service.EditAction(r.Context(), r.PathValue("id"), r.PathValue("actionId"), details, httpx.Actor(r))
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, result)
	}, logger))
	mux.HandleFunc("DELETE /api/tickets/{id}/actions/{actionId}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		if err := validate.ID(r.PathValue("actionId")); err != nil {
			return err
		}
		if err := service.DeleteAction(r.Context(), r.PathValue("id"), r.PathValue("actionId")); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}, logger))
}
