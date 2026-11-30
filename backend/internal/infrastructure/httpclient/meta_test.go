package httpclient

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

func signature(raw []byte) string {
	mac := hmac.New(sha256.New, []byte("fixture-secret"))
	mac.Write(raw)
	return fmt.Sprintf("sha256=%x", mac.Sum(nil))
}
func TestWebhookSignatureTimestampAndSender(t *testing.T) {
	meta := NewMeta(config.Meta{SenderID: "123", AppSecret: "fixture-secret", VerifyToken: "fixture-verify", Skew: time.Minute}, nil)
	now := time.Unix(1800000000, 0).UTC()
	body := func(sender string, seconds int64) []byte {
		return []byte(fmt.Sprintf(`{"object":"whatsapp_business_account","entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":%q},"messages":[{"from":"6281234567890","id":"in","timestamp":"%d","type":"image","image":{"id":"private-media","caption":"printer"}}],"statuses":[{"id":"out","status":"read","timestamp":"%d"}]}}]}]}`, sender, seconds, now.Unix()))
	}
	raw := body("123", now.Unix()-3)
	messages, receipts, err := meta.Decode(raw, signature(raw), now)
	if err != nil || len(messages) != 1 || len(receipts) != 1 || messages[0].Text != "printer" || messages[0].Phone != "+6281234567890" || messages[0].SentAt != now.Add(-3*time.Second) || receipts[0].Status != "read" {
		t.Fatalf("decode %v %v %v", messages, receipts, err)
	}
	if _, _, err := meta.Decode(raw, "invalid", now); !errors.Is(err, domain.Forbidden) {
		t.Fatal("invalid signature accepted")
	}
	raw = body("123", now.Unix()+61)
	if _, _, err := meta.Decode(raw, signature(raw), now); !errors.Is(err, domain.Invalid) {
		t.Fatal("future timestamp accepted")
	}
	raw = body("999", now.Unix())
	messages, receipts, err = meta.Decode(raw, signature(raw), now)
	if err != nil || len(messages)+len(receipts) != 0 {
		t.Fatal("foreign sender processed")
	}
	if challenge, err := meta.Challenge("subscribe", "fixture-verify", "12345"); err != nil || challenge != "12345" {
		t.Fatal("challenge failed")
	}
	if _, err := meta.Challenge("subscribe", "wrong", "12345"); !errors.Is(err, domain.Forbidden) {
		t.Fatal("wrong verify token accepted")
	}
}

type response func(*http.Request) (*http.Response, error)

func (s response) RoundTrip(r *http.Request) (*http.Response, error) { return s(r) }
func TestMetaSendClassifiesOutcome(t *testing.T) {
	for _, tc := range []struct {
		code    int
		payload string
		want    error
	}{
		{200, `{"messages":[{"id":"accepted"}]}`, nil},
		{200, `{}`, usecase.AmbiguousDelivery},
		{429, `{}`, usecase.RetryDelivery},
		{503, `{}`, usecase.RetryDelivery},
		{400, `{}`, usecase.RejectedDelivery},
		{0, "", usecase.AmbiguousDelivery},
	} {
		client := &http.Client{Transport: response(func(r *http.Request) (*http.Response, error) {
			body, _ := io.ReadAll(r.Body)
			if r.URL.String() != "https://graph.facebook.com/v25.0/123/messages" || r.Header.Get("Authorization") != "Bearer fixture-token" || !strings.Contains(string(body), `"to":"6281234567890"`) {
				t.Errorf("invalid provider request")
			}
			if tc.code == 0 {
				return nil, context.DeadlineExceeded
			}
			return &http.Response{StatusCode: tc.code, Body: io.NopCloser(strings.NewReader(tc.payload)), Header: make(http.Header)}, nil
		})}
		meta := NewMeta(config.Meta{SenderID: "123", Version: "v25.0", AccessToken: "fixture-token"}, client)
		id, err := meta.Send(context.Background(), "+6281234567890", "example")
		if !errors.Is(err, tc.want) || (err == nil && id != "accepted") {
			t.Fatalf("code %d got %q %v", tc.code, id, err)
		}
	}
}
