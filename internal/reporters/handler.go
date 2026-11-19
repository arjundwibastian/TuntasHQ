package reporters

import (
	"log/slog"
	"net/http"

	"tuntashq/internal/httpx"
	"tuntashq/internal/validate"
)

func parse(w http.ResponseWriter, r *http.Request, create bool) (Change, error) {
	object, err := httpx.Decode(w, r, "departmentName", "phone", "active", "username", "password")
	if err != nil {
		return Change{}, err
	}
	var change Change
	change.DepartmentName, err = object.String("departmentName", create)
	if err != nil {
		return change, err
	}
	change.Phone, err = object.String("phone", create)
	if err != nil {
		return change, err
	}
	change.Username, err = object.String("username", create)
	if err != nil {
		return change, err
	}
	change.Password, err = object.String("password", create)
	if err != nil {
		return change, err
	}
	change.Active, err = object.Bool("active")
	return change, err
}
func Register(mux *http.ServeMux, service *Service, logger *slog.Logger) {
	mux.HandleFunc("GET /api/reporters", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		page, err := validate.Pagination(r.URL.Query())
		if err != nil {
			return err
		}
		rows, err := service.List(r.Context(), page)
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, struct {
			Data []Reporter `json:"data"`
			validate.Page
		}{rows, page})
	}, logger))
	mux.HandleFunc("POST /api/reporters", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		change, err := parse(w, r, true)
		if err != nil {
			return err
		}
		active := true
		if change.Active != nil {
			active = *change.Active
		}
		row, err := service.Create(r.Context(), Input{*change.DepartmentName, *change.Phone, *change.Username, *change.Password, active})
		if err != nil {
			return err
		}
		return httpx.JSON(w, 201, row)
	}, logger))
	mux.HandleFunc("GET /api/reporters/{id}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		row, err := service.Get(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, row)
	}, logger))
	mux.HandleFunc("PATCH /api/reporters/{id}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		change, err := parse(w, r, false)
		if err != nil {
			return err
		}
		row, err := service.Update(r.Context(), r.PathValue("id"), change)
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, row)
	}, logger))
	mux.HandleFunc("DELETE /api/reporters/{id}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		if err := service.Delete(r.Context(), r.PathValue("id")); err != nil {
			return err
		}
		w.WriteHeader(204)
		return nil
	}, logger))
}
