package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"testing"
	"time"
)

func TestRawSignatureAndChallenge(t *testing.T) {
	body := []byte(`{ "entry": [] }`)
	mac := hmac.New(sha256.New, []byte("synthetic-secret"))
	_, _ = mac.Write(body)
	signature := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if err := VerifySignature(body, signature, "synthetic-secret"); err != nil {
		t.Fatal(err)
	}
	if VerifySignature(append(body, ' '), signature, "synthetic-secret") == nil || VerifySignature(body, "", "synthetic-secret") == nil {
		t.Fatal("unsigned/tampered event accepted")
	}
	q := url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {"synthetic-token"}, "hub.challenge": {"0012345"}}
	challenge, err := VerifySubscription(q, "synthetic-token")
	if err != nil || challenge != "0012345" {
		t.Fatal("challenge changed")
	}
	if _, err = VerifySubscription(q, "wrong"); err == nil {
		t.Fatal("wrong subscription token accepted")
	}
}
func webhook(messages []map[string]any, statuses []map[string]any) []byte {
	body, _ := json.Marshal(map[string]any{"object": "whatsapp_business_account", "entry": []any{map[string]any{"changes": []any{map[string]any{"field": "messages", "value": map[string]any{"metadata": map[string]string{"phone_number_id": "123"}, "messages": messages, "statuses": statuses}}}}}})
	return body
}
func TestProviderAdapterSeparatesActivityAndDiscardsMedia(t *testing.T) {
	at := time.Date(2026, 11, 19, 12, 0, 0, 0, time.UTC)
	messages := []map[string]any{{"id": "caption", "from": "6281234567890", "timestamp": "1795089600", "type": "image", "image": map[string]string{"caption": "/cancel", "id": "discard-me"}}, {"id": "voice", "from": "6281234567890", "timestamp": "1795089600", "type": "audio"}, {"id": "reaction", "from": "6281234567890", "timestamp": "1795089600", "type": "reaction"}}
	incoming, statuses, err := Adapt(webhook(messages, []map[string]any{{"id": "sent", "status": "read", "timestamp": "1795089600"}}), "123", at, 60)
	if err != nil {
		t.Fatal(err)
	}
	if len(incoming) != 3 || len(statuses) != 1 || incoming[0].Content.Kind != "caption" || incoming[0].Content.Text != "/cancel" || incoming[1].Content.Kind != "unsupported" || incoming[2].Content.Kind != "reaction" {
		t.Fatal("adapter contract changed")
	}
	encoded, _ := json.Marshal(incoming)
	if string(encoded) == "" || contains(string(encoded), "discard-me") {
		t.Fatal("media data retained")
	}
}
func contains(s, part string) bool {
	for i := 0; i+len(part) <= len(s); i++ {
		if s[i:i+len(part)] == part {
			return true
		}
	}
	return false
}
func TestMalformedFutureAndGroupEvents(t *testing.T) {
	at := time.Unix(1000, 0)
	for _, timestamp := range []any{nil, "nope", "-10", "1061", 1000} {
		message := map[string]any{"id": "event", "from": "6281234567890", "timestamp": timestamp, "type": "text", "text": map[string]string{"body": "/report"}}
		if _, _, err := Adapt(webhook([]map[string]any{message}, []map[string]any{}), "123", at, 60); err == nil {
			t.Fatalf("bad timestamp accepted: %v", timestamp)
		}
	}
	message := map[string]any{"id": "group", "from": "6281234567890", "timestamp": "1000", "type": "text", "text": map[string]string{"body": "/report"}, "group_id": "excluded"}
	incoming, _, err := Adapt(webhook([]map[string]any{message}, []map[string]any{}), "123", at, 60)
	if err != nil || len(incoming) != 0 {
		t.Fatal("group event admitted")
	}
}
