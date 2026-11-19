package auth

import (
	"log/slog"
	"net/http"

	"tuntashq/internal/fault"
	"tuntashq/internal/httpx"
	"tuntashq/internal/validate"
)

func LoginHandler(service *Service, logger *slog.Logger) http.Handler {
	limiter := httpx.NewLimiter("Too many login attempts; retry in one minute")
	return httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if !limiter.Allow(w, r) {
			return nil
		}
		object, err := httpx.Decode(w, r, "username", "password")
		if err != nil {
			return err
		}
		username, err := object.String("username", true)
		if err != nil {
			return err
		}
		password, err := object.String("password", true)
		if err != nil {
			return err
		}
		name := validate.Trim(*username)
		if name == "" || validate.Length(name) > 100 {
			return fault.Invalid("username")
		}
		if *password == "" || validate.Length(*password) > 1024 {
			return fault.Invalid("password")
		}
		login, err := service.Login(r.Context(), name, *password)
		if err != nil {
			return err
		}
		return httpx.JSON(w, 200, login)
	}, logger)
}
func RequireAdmin(service *Service, logger *slog.Logger, next http.Handler) http.Handler {
	return httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		id, err := service.Authenticate(r.Context(), r.Header.Get("Authorization"))
		if err != nil {
			return err
		}
		next.ServeHTTP(w, httpx.WithActor(r, id))
		return nil
	}, logger)
}
