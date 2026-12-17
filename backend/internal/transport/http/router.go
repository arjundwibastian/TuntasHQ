package apihttp

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"tuntashq/internal/domain"
	"tuntashq/internal/handler"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

type actorReader interface {
	Actor(context.Context, bool, string) (domain.Actor, error)
}
type RouterOptions struct {
	Origin, TrustedProxy string
	Secure               bool
}

func NewRouter(auth *handler.AuthHandler, reporters *handler.ReporterHandler, tickets *handler.TicketHandler, hook *handler.WebhookHandler, identity actorReader, ready func(context.Context) error, options RouterOptions, logger *slog.Logger) http.Handler {
	mux := http.NewServeMux()
	fail := handler.Errors(logger)
	admin := middleware.Auth(identity, fail, false, options.Secure)
	portal := middleware.Auth(identity, fail, true, options.Secure)
	adminLimit := middleware.NewLimiter(options.TrustedProxy)
	portalLimit := middleware.NewLimiter(options.TrustedProxy)
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := ready(r.Context()); err != nil {
			fail(w, r, domain.Unavailable)
			return
		}
		handler.Resource(w, 200, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("POST /api/auth/login", middleware.LoginLimit(adminLimit, fail, auth.AdminLogin))
	mux.HandleFunc("POST /api/auth/logout", admin(auth.AdminLogout))
	mux.HandleFunc("POST /api/portal/auth/login", middleware.Origin(options.Origin, fail, middleware.LoginLimit(portalLimit, fail, auth.PortalLogin)))
	mux.HandleFunc("POST /api/portal/auth/logout", middleware.Origin(options.Origin, fail, auth.Logout))
	mux.HandleFunc("GET /api/portal/auth/me", portal(auth.Me))
	mux.HandleFunc("GET /api/portal/tickets", portal(tickets.PortalList))
	mux.HandleFunc("POST /api/portal/tickets", middleware.Origin(options.Origin, fail, portal(tickets.PortalSubmit)))
	mux.HandleFunc("GET /api/portal/tickets/{id}", portal(tickets.PortalDetail))
	mux.HandleFunc("GET /api/reporters", admin(reporters.List))
	mux.HandleFunc("POST /api/reporters", admin(reporters.Create))
	mux.HandleFunc("GET /api/reporters/{id}", admin(reporters.Read))
	mux.HandleFunc("PATCH /api/reporters/{id}", admin(reporters.Update))
	mux.HandleFunc("DELETE /api/reporters/{id}", admin(reporters.Delete))
	mux.HandleFunc("GET /api/tickets", admin(tickets.AdminList))
	mux.HandleFunc("GET /api/tickets/{id}", admin(tickets.AdminDetail))
	mux.HandleFunc("PATCH /api/tickets/{id}", admin(tickets.AdminUpdate))
	mux.HandleFunc("DELETE /api/tickets/{id}", admin(tickets.AdminDelete))
	mux.HandleFunc("POST /api/tickets/{id}/actions", admin(tickets.Mutate(usecase.Add, 201)))
	mux.HandleFunc("PATCH /api/tickets/{id}/actions/{actionId}", admin(tickets.Mutate(usecase.Edit, 200)))
	mux.HandleFunc("DELETE /api/tickets/{id}/actions/{actionId}", admin(tickets.Mutate(usecase.Remove, 204)))
	mux.HandleFunc("POST /api/tickets/{id}/resolve", admin(tickets.Mutate(usecase.Resolve, 201)))
	mux.HandleFunc("GET /webhooks/whatsapp", hook.Verify)
	mux.HandleFunc("POST /webhooks/whatsapp", hook.Receive)
	return middleware.Base(logger, fail, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, pattern := mux.Handler(r); pattern != "" {
			mux.ServeHTTP(w, r)
			return
		}
		var allowed []string
		for _, method := range []string{"GET", "HEAD", "POST", "PATCH", "DELETE"} {
			candidate := r.Clone(r.Context())
			candidate.Method = method
			if _, pattern := mux.Handler(candidate); pattern != "" {
				allowed = append(allowed, method)
			}
		}
		if len(allowed) > 0 {
			w.Header().Set("Allow", strings.Join(allowed, ", "))
			handler.Failure(w, 405, "method_not_allowed", "Method not allowed")
			return
		}
		fail(w, r, domain.Missing)
	}))
}
