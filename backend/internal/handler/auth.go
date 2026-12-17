package handler

import (
	"context"
	"net/http"

	"tuntashq/internal/domain"
	"tuntashq/internal/dto"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

type SessionUseCase interface {
	Login(context.Context, usecase.LoginInput) (usecase.LoginOutput, error)
	Logout(context.Context, string) error
	AdminLogout(context.Context, string) error
}
type AuthHandler struct {
	auth   SessionUseCase
	fail   middleware.WriteError
	secure bool
}

func NewAuth(auth SessionUseCase, fail middleware.WriteError, secure bool) *AuthHandler {
	return &AuthHandler{auth: auth, fail: fail, secure: secure}
}
func account(a domain.Actor) dto.Account {
	return dto.Account{ID: a.ID, Username: a.Username, Department: a.Department}
}
func (h *AuthHandler) AdminLogin(w http.ResponseWriter, r *http.Request)  { h.login(w, r, false) }
func (h *AuthHandler) PortalLogin(w http.ResponseWriter, r *http.Request) { h.login(w, r, true) }
func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request, portal bool) {
	var req dto.LoginRequest
	if err := decode(w, r, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	result, err := h.auth.Login(r.Context(), usecase.LoginInput{Username: req.Username, Password: req.Password, Reporter: portal})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if portal {
		http.SetCookie(w, &http.Cookie{Name: middleware.CookieName, Value: result.Token, Path: "/api/portal", Expires: result.ExpiresAt.UTC(), MaxAge: int(usecase.SessionLifetime.Seconds()), HttpOnly: true, Secure: h.secure, SameSite: http.SameSiteStrictMode})
		Resource(w, 200, account(result.Actor))
		return
	}
	Resource(w, 200, dto.AdminLogin{Token: result.Token, ExpiresAt: timestamp(result.ExpiresAt)})
}
func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	Resource(w, 200, account(middleware.Actor(r)))
}
func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.Logout(r.Context(), middleware.ReporterToken(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	middleware.ClearCookie(w, h.secure)
	w.WriteHeader(http.StatusNoContent)
}
func (h *AuthHandler) AdminLogout(w http.ResponseWriter, r *http.Request) {
	if err := h.auth.AdminLogout(r.Context(), middleware.AdminToken(r)); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
