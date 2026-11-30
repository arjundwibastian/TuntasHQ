package handler

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/domain"
	"tuntashq/internal/infrastructure/httpclient"
)

type webhookCapture struct {
	messages []domain.Message
	receipts []domain.Receipt
	fail     error
}

func (f *webhookCapture) Receive(_ context.Context, m domain.Message) error {
	if f.fail != nil {
		return f.fail
	}
	f.messages = append(f.messages, m)
	return nil
}
func (f *webhookCapture) Delivery(_ context.Context, r domain.Receipt) error {
	f.receipts = append(f.receipts, r)
	return nil
}
func TestSignedSyntheticWebhookHTTP(t *testing.T) {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	capture := &webhookCapture{}
	meta := httpclient.NewMeta(config.Meta{SenderID: "123", AppSecret: "synthetic-secret", VerifyToken: "test-only", Skew: time.Minute}, nil)
	hook := NewWebhook(capture, meta, Errors(logger))
	challenge := httptest.NewRecorder()
	hook.Verify(challenge, httptest.NewRequest("GET", "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=test-only&hub.challenge=123", nil))
	if challenge.Code != 200 || challenge.Body.String() != "123" {
		t.Fatal(challenge.Code, challenge.Body)
	}
	body := fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{
  "metadata":{"phone_number_id":"123"},
  "messages":[{"from":"6281234567890","id":"synthetic-in","timestamp":"%d","type":"text","text":{"body":"/report"}}],
  "statuses":[{"id":"synthetic-out","status":"delivered","timestamp":"%d"}]
 }}]}]}`, time.Now().Unix(), time.Now().Unix())
	mac := hmac.New(sha256.New, []byte("synthetic-secret"))
	io.WriteString(mac, body)
	sig := fmt.Sprintf("sha256=%x", mac.Sum(nil))
	deliver := func(signature string) *httptest.ResponseRecorder {
		req := httptest.NewRequest("POST", "/webhooks/whatsapp", strings.NewReader(body))
		req.Header.Set("X-Hub-Signature-256", signature)
		response := httptest.NewRecorder()
		hook.Receive(response, req)
		return response
	}
	if res := deliver("invalid"); res.Code != 403 || len(capture.messages)+len(capture.receipts) != 0 {
		t.Fatal(res.Code, res.Body)
	}
	capture.fail = domain.Unavailable
	if res := deliver(sig); res.Code != 503 || len(capture.messages)+len(capture.receipts) != 0 {
		t.Fatal(res.Code, res.Body)
	}
	capture.fail = nil
	if res := deliver(sig); res.Code != 200 || res.Body.String() != "EVENT_RECEIVED" {
		t.Fatal(res.Code, res.Body)
	}
	if len(capture.messages) != 1 || capture.messages[0].Text != "/report" || len(capture.receipts) != 1 || capture.receipts[0].Status != "delivered" {
		t.Fatal("synthetic events not routed to the correct processing paths")
	}
}
