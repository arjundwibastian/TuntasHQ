package whatsapp

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"net/url"
	"regexp"
	"strconv"
	"time"

	"tuntashq/internal/conversations"
	"tuntashq/internal/fault"
	"tuntashq/internal/outbox"
	"tuntashq/internal/validate"
)

func VerifySignature(body []byte, signature, secret string) error {
	if !regexp.MustCompile(`^sha256=[0-9a-f]{64}$`).MatchString(signature) {
		return fault.New(401, "INVALID_SIGNATURE", "Invalid webhook signature")
	}
	supplied, err := hex.DecodeString(signature[7:])
	if err != nil {
		return fault.New(401, "INVALID_SIGNATURE", "Invalid webhook signature")
	}
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = mac.Write(body)
	if !hmac.Equal(mac.Sum(nil), supplied) {
		return fault.New(401, "INVALID_SIGNATURE", "Invalid webhook signature")
	}
	return nil
}
func VerifySubscription(query url.Values, token string) (string, error) {
	if len(query["hub.mode"]) != 1 || query.Get("hub.mode") != "subscribe" || len(query["hub.verify_token"]) != 1 || len(query["hub.challenge"]) != 1 || query.Get("hub.challenge") == "" || validate.Length(query.Get("hub.challenge")) > 512 {
		return "", fault.Invalid()
	}
	if subtle.ConstantTimeCompare([]byte(query.Get("hub.verify_token")), []byte(token)) != 1 {
		return "", fault.New(401, "INVALID_VERIFY_TOKEN", "Verification failed")
	}
	return query.Get("hub.challenge"), nil
}

type providerMessage struct {
	ID        *string         `json:"id"`
	From      *string         `json:"from"`
	Timestamp *string         `json:"timestamp"`
	Type      *string         `json:"type"`
	Text      json.RawMessage `json:"text"`
	Image     json.RawMessage `json:"image"`
	GroupID   json.RawMessage `json:"group_id"`
}
type providerStatus struct {
	ID        *string `json:"id"`
	Status    *string `json:"status"`
	Timestamp *string `json:"timestamp"`
}

func providerTime(text *string) (time.Time, error) {
	if text == nil || !regexp.MustCompile(`^\d{1,12}$`).MatchString(*text) {
		return time.Time{}, fault.Invalid("timestamp")
	}
	seconds, err := strconv.ParseInt(*text, 10, 64)
	if err != nil {
		return time.Time{}, fault.Invalid("timestamp")
	}
	return time.Unix(seconds, 0).UTC(), nil
}
func optionalText(raw json.RawMessage, image bool) (*string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	if string(raw) == "null" {
		return nil, fault.Invalid()
	}
	if image {
		var value struct {
			Caption *string `json:"caption"`
		}
		if err := json.Unmarshal(raw, &value); err != nil {
			return nil, fault.Invalid()
		}
		var keys map[string]json.RawMessage
		if err := json.Unmarshal(raw, &keys); err != nil {
			return nil, fault.Invalid()
		}
		if caption, exists := keys["caption"]; exists && string(caption) == "null" {
			return nil, fault.Invalid()
		}
		return value.Caption, nil
	}
	var value struct {
		Body *string `json:"body"`
	}
	if err := json.Unmarshal(raw, &value); err != nil || value.Body == nil {
		return nil, fault.Invalid()
	}
	return value.Body, nil
}
func Adapt(body []byte, phoneID string, receivedAt time.Time, maxFutureSkew int) ([]conversations.Incoming, []outbox.Delivery, error) {
	if !json.Valid(body) {
		return nil, nil, fault.New(400, "INVALID_JSON", "Malformed webhook JSON")
	}
	var envelope struct {
		Object string `json:"object"`
		Entry  *[]struct {
			Changes *[]struct {
				Field *string         `json:"field"`
				Value json.RawMessage `json:"value"`
			} `json:"changes"`
		} `json:"entry"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, nil, fault.Invalid()
	}
	if envelope.Object != "whatsapp_business_account" || envelope.Entry == nil {
		return nil, nil, fault.Invalid()
	}
	messages := []conversations.Incoming{}
	statuses := []outbox.Delivery{}
	for _, entry := range *envelope.Entry {
		if entry.Changes == nil {
			return nil, nil, fault.Invalid("changes")
		}
		for _, change := range *entry.Changes {
			if change.Field == nil {
				return nil, nil, fault.Invalid("field")
			}
			if *change.Field != "messages" {
				continue
			}
			var value struct {
				Metadata *struct {
					PhoneID *string `json:"phone_number_id"`
				} `json:"metadata"`
				Messages json.RawMessage `json:"messages"`
				Statuses json.RawMessage `json:"statuses"`
			}
			if err := json.Unmarshal(change.Value, &value); err != nil || value.Metadata == nil || value.Metadata.PhoneID == nil {
				return nil, nil, fault.Invalid("metadata")
			}
			var incoming []providerMessage
			var delivery []providerStatus
			if len(value.Messages) > 0 {
				if string(value.Messages) == "null" || json.Unmarshal(value.Messages, &incoming) != nil {
					return nil, nil, fault.Invalid("messages")
				}
			}
			if len(value.Statuses) > 0 {
				if string(value.Statuses) == "null" || json.Unmarshal(value.Statuses, &delivery) != nil {
					return nil, nil, fault.Invalid("statuses")
				}
			}
			for _, m := range incoming {
				if m.ID == nil || *m.ID == "" || validate.Length(*m.ID) > 512 || m.From == nil || !regexp.MustCompile(`^[1-9]\d{7,14}$`).MatchString(*m.From) || m.Type == nil {
					return nil, nil, fault.Invalid("messages")
				}
				at, err := providerTime(m.Timestamp)
				if err != nil {
					return nil, nil, err
				}
				text, err := optionalText(m.Text, false)
				if err != nil {
					return nil, nil, err
				}
				caption, err := optionalText(m.Image, true)
				if err != nil {
					return nil, nil, err
				}
				if *value.Metadata.PhoneID != phoneID || len(m.GroupID) > 0 {
					continue
				}
				if at.After(receivedAt.Add(time.Duration(maxFutureSkew) * time.Second)) {
					return nil, nil, fault.New(400, "FUTURE_TIMESTAMP", "Provider timestamp exceeds configured clock skew")
				}
				content := conversations.Content{Kind: "unsupported"}
				switch *m.Type {
				case "text":
					if text == nil {
						return nil, nil, fault.New(400, "INVALID_PROVIDER_MESSAGE", "Text body missing")
					}
					content = conversations.Content{Kind: "text", Text: *text}
				case "image":
					if caption != nil {
						content = conversations.Content{Kind: "caption", Text: *caption}
					}
				case "reaction":
					content.Kind = "reaction"
				}
				messages = append(messages, conversations.Incoming{ID: *m.ID, Phone: "+" + *m.From, ProviderAt: at, ReceivedAt: receivedAt, Content: content})
			}
			for _, status := range delivery {
				if status.ID == nil || *status.ID == "" || status.Status == nil {
					return nil, nil, fault.Invalid("statuses")
				}
				switch *status.Status {
				case "sent", "delivered", "read", "failed":
				default:
					return nil, nil, fault.Invalid("status")
				}
				at, err := providerTime(status.Timestamp)
				if err != nil {
					return nil, nil, err
				}
				if *value.Metadata.PhoneID == phoneID {
					statuses = append(statuses, outbox.Delivery{ID: *status.ID, Status: *status.Status, At: at})
				}
			}
		}
	}
	return messages, statuses, nil
}
