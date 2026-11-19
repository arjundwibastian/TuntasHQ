package app

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/auth"
	"tuntashq/internal/config"
	"tuntashq/internal/conversations"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/httpx"
	"tuntashq/internal/outbox"
	"tuntashq/internal/portal"
	"tuntashq/internal/reporters"
	"tuntashq/internal/tickets"
	"tuntashq/internal/whatsapp"
)

type Options struct {
	Sender outbox.Sender
	Clock  database.Clock
}
type Application struct {
	Handler       http.Handler
	Auth          *auth.Service
	Reporters     *reporters.Service
	Portal        *portal.Service
	Tickets       *tickets.Service
	Conversations *conversations.Service
	Outbox        *outbox.Service
}

func New(cfg config.Config, pool *pgxpool.Pool, logger *slog.Logger, options Options) (*Application, error) {
	admin, err := auth.New(pool)
	if err != nil {
		return nil, err
	}
	browser, err := portal.New(pool)
	if err != nil {
		return nil, err
	}
	conversationService := conversations.New(pool, logger, options.Clock)
	sender := options.Sender
	if sender == nil {
		sender = whatsapp.NewClient(cfg, nil)
	}
	outgoing := outbox.New(pool, sender, conversationService, logger)
	accounts := reporters.New(pool, conversations.RevokeReporter)
	work := tickets.New(pool)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		return httpx.JSON(w, 200, struct {
			Status string `json:"status"`
		}{"ok"})
	}, logger))
	mux.Handle("POST /api/auth/login", auth.LoginHandler(admin, logger))
	mux.Handle("/api/portal/", portal.Handler(browser, cfg, logger))
	administrative := http.NewServeMux()
	reporters.Register(administrative, accounts, logger)
	tickets.Register(administrative, work, logger)
	missing := httpx.Adapt(func(http.ResponseWriter, *http.Request) error {
		return fault.New(404, "NOT_FOUND", "Endpoint not found")
	}, logger)
	administrative.HandleFunc("/", missing)
	mux.Handle("/api/", auth.RequireAdmin(admin, logger, administrative))
	whatsapp.Register(mux, cfg, conversationService, outgoing, logger)
	mux.HandleFunc("/", missing)
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", database.UUID())
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		defer func() {
			if recovered := recover(); recovered != nil {
				logger.Error("request_panicked")
				httpx.WriteError(w, fault.New(500, "INTERNAL_ERROR", "Request could not be saved; retry later"), logger)
			}
		}()
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			if err := httpx.ValidateAPIBody(w, r); err != nil {
				httpx.WriteError(w, err, logger)
				return
			}
		}
		if len(r.URL.Path) > 1 && strings.HasSuffix(r.URL.Path, "/") {
			copyURL := *r.URL
			copyURL.Path = strings.TrimRight(copyURL.Path, "/")
			r = r.Clone(r.Context())
			r.URL = &copyURL
		}
		mux.ServeHTTP(w, r.WithContext(ctx))
	})
	return &Application{handler, admin, accounts, browser, work, conversationService, outgoing}, nil
}
