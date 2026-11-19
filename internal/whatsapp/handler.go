package whatsapp

import (
	"log/slog"
	"net/http"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/conversations"
	"tuntashq/internal/fault"
	"tuntashq/internal/httpx"
	"tuntashq/internal/outbox"
)

func Register(mux *http.ServeMux, cfg config.Config, conversations *conversations.Service, outgoing *outbox.Service, logger *slog.Logger) {
	mux.HandleFunc("GET /webhooks/whatsapp", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		challenge, err := VerifySubscription(r.URL.Query(), cfg.VerifyToken)
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(200)
		_, err = w.Write([]byte(challenge))
		return err
	}, logger))
	mux.HandleFunc("POST /webhooks/whatsapp", httpx.Adapt(func(w http.ResponseWriter, r *http.Request) error {
		if !httpx.IsJSON(r) {
			return fault.New(400, "RAW_BODY_REQUIRED", "Expected JSON webhook")
		}
		body, err := httpx.ReadBody(w, r, 256*1024)
		if err != nil {
			return err
		}
		if err = VerifySignature(body, r.Header.Get("X-Hub-Signature-256"), cfg.AppSecret); err != nil {
			return err
		}
		messages, statuses, err := Adapt(body, cfg.PhoneNumberID, time.Now().UTC(), cfg.MaxFutureSkew)
		if err != nil {
			return err
		}
		for _, message := range messages {
			if err = conversations.Receive(r.Context(), message); err != nil {
				return err
			}
		}
		for _, status := range statuses {
			if err = outgoing.Delivery(r.Context(), status); err != nil {
				return err
			}
		}
		return httpx.JSON(w, 200, struct {
			Received bool `json:"received"`
		}{true})
	}, logger))
}
