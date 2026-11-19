package portal

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/fault"
	"tuntashq/internal/httpx"
	"tuntashq/internal/validate"
)

const CookieName = "tuntashq_reporter"

type accountKey struct{}

func sessionToken(r *http.Request) string {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return cookie.Value
}
func cookie(config config.Config, token string, clear bool) *http.Cookie {
	value := &http.Cookie{Name: CookieName, Value: token, Path: "/api/portal", HttpOnly: true, Secure: config.Environment == "production", SameSite: http.SameSiteStrictMode}
	if clear {
		value.Expires = time.Unix(0, 0).UTC()
	} else {
		value.MaxAge = 3600
		value.Expires = time.Now().Add(time.Hour).UTC()
	}
	return value
}
func parseQuery(r *http.Request) (Query, error) {
	values := r.URL.Query()
	if err := httpx.StrictQuery(values, "q", "status", "department", "page", "limit"); err != nil {
		return Query{}, err
	}
	page, err := validate.Pagination(values)
	if err != nil {
		return Query{}, err
	}
	q := Query{Page: page}
	q.Search, err = httpx.QueryString(values, "q")
	if err != nil {
		return q, err
	}
	if q.Search != nil {
		value := validate.Trim(*q.Search)
		q.Search = &value
		if validate.Length(value) > 200 || strings.ContainsRune(value, 0) {
			return q, fault.Invalid("q")
		}
	}
	q.Status, err = httpx.QueryString(values, "status")
	if err != nil {
		return q, err
	}
	if q.Status != nil && !validate.Status(*q.Status) {
		return q, fault.Invalid("status")
	}
	q.Department, err = httpx.QueryString(values, "department")
	if err != nil {
		return q, err
	}
	if q.Department != nil && (validate.Length(*q.Department) < 1 || validate.Length(*q.Department) > 200 || strings.ContainsRune(*q.Department, 0)) {
		return q, fault.Invalid("department")
	}
	return q, nil
}
func Handler(service *Service, cfg config.Config, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	limiter := httpx.NewLimiter("Terlalu banyak percobaan. Coba lagi dalam satu menit.")
	guard := func(r *http.Request) error {
		if r.Header.Get("Origin") != cfg.PortalOrigin || r.Header.Get("X-TuntasHQ-Request") != "1" {
			return fault.New(403, "ORIGIN_REJECTED", "Permintaan tidak diizinkan.")
		}
		return nil
	}
	mux.HandleFunc("POST /api/portal/auth/login", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := guard(r); err != nil {
			return err
		}
		if !limiter.Allow(w, r) {
			return nil
		}
		object, err := httpx.Decode(w, r, "username", "password")
		if err != nil {
			var f *fault.Error
			if errors.As(err, &f) && f.Code == "INVALID_BODY" {
				return err
			}
			return invalidLogin()
		}
		name, err := object.String("username", true)
		if err != nil {
			return invalidLogin()
		}
		password, err := object.String("password", true)
		if err != nil {
			return invalidLogin()
		}
		username, err := validate.Username(*name)
		if err != nil || *password == "" || validate.Length(*password) > 1024 {
			return invalidLogin()
		}
		account, token, err := service.Login(r.Context(), username, *password)
		if err != nil {
			return err
		}
		http.SetCookie(w, cookie(cfg, token, false))
		return httpx.JSON(w, 200, account)
	}, logger))
	mux.HandleFunc("POST /api/portal/auth/logout", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := guard(r); err != nil {
			return err
		}
		if err := service.Logout(r.Context(), sessionToken(r)); err != nil {
			return err
		}
		http.SetCookie(w, cookie(cfg, "", true))
		w.WriteHeader(204)
		return nil
	}, logger))
	protected := http.NewServeMux()
	protected.HandleFunc("GET /api/portal/auth/me", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		account, ok := r.Context().Value(accountKey{}).(Account)
		if !ok {
			return fault.New(500, "INTERNAL_ERROR", "Request could not be saved; retry later")
		}
		return httpx.JSON(w, 200, account)
	}, logger))
	protected.HandleFunc("GET /api/portal/tickets", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		input, err := parseQuery(r)
		if err != nil {
			return err
		}
		result, err := service.List(r.Context(), input)
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, result)
	}, logger))
	protected.HandleFunc("GET /api/portal/tickets/{id}", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if err := validate.ID(r.PathValue("id")); err != nil {
			return err
		}
		result, err := service.Ticket(r.Context(), r.PathValue("id"))
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, result)
	}, logger))
	protected.HandleFunc("/", httpx.Adapt(func(http.ResponseWriter, *http.Request) error {
		return fault.New(404, "NOT_FOUND", "Endpoint tidak ditemukan.")
	}, logger))
	mux.Handle("/", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		account, err := service.Authenticate(r.Context(), sessionToken(r))
		if err != nil {
			var f *fault.Error
			if errors.As(err, &f) && f.Status == 401 {
				http.SetCookie(w, cookie(cfg, "", true))
			}
			return err
		}
		protected.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), accountKey{}, account)))
		return nil
	}, logger))
	return mux
}
