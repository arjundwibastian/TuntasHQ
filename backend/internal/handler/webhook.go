package handler

import (
	"context"
	"io"
	"net/http"
	"time"

	"tuntashq/internal/domain"
	"tuntashq/internal/middleware"
)

type ReportingUseCase interface {
	Receive(context.Context, domain.Message) error
	Delivery(context.Context, domain.Receipt) error
}
type WebhookDecoder interface {
	Challenge(string, string, string) (string, error)
	Decode([]byte, string, time.Time) ([]domain.Message, []domain.Receipt, error)
}
type WebhookHandler struct {
	reporting ReportingUseCase
	decoder   WebhookDecoder
	fail      middleware.WriteError
}

func NewWebhook(reporting ReportingUseCase, decoder WebhookDecoder, fail middleware.WriteError) *WebhookHandler {
	return &WebhookHandler{reporting: reporting, decoder: decoder, fail: fail}
}
func (h *WebhookHandler) Verify(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	challenge, err := h.decoder.Challenge(q.Get("hub.mode"), q.Get("hub.verify_token"), q.Get("hub.challenge"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, challenge)
}
func (h *WebhookHandler) Receive(w http.ResponseWriter, r *http.Request) {
	received := time.Now().UTC()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		h.fail(w, r, domain.Invalid)
		return
	}
	messages, receipts, err := h.decoder.Decode(body, r.Header.Get("X-Hub-Signature-256"), received)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	for _, message := range messages {
		if err := h.reporting.Receive(r.Context(), message); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	for _, receipt := range receipts {
		if err := h.reporting.Delivery(r.Context(), receipt); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = io.WriteString(w, "EVENT_RECEIVED")
}
