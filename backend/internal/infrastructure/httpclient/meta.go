package httpclient

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
)

type Meta struct {
	cfg    config.Meta
	client *http.Client
}

func NewMeta(cfg config.Meta, client *http.Client) *Meta { return &Meta{cfg: cfg, client: client} }
func (m *Meta) Enabled() bool                            { return m.cfg.SenderID != "" }
func (m *Meta) Challenge(mode, token, challenge string) (string, error) {
	if !m.Enabled() {
		return "", domain.Unavailable
	}
	if mode != "subscribe" || !hmac.Equal([]byte(m.cfg.VerifyToken), []byte(token)) || challenge == "" || len(challenge) > 256 {
		return "", domain.Forbidden
	}
	return challenge, nil
}

type webhook struct {
	Object string `json:"object"`
	Entry  []struct {
		Changes []struct {
			Field string `json:"field"`
			Value struct {
				Metadata struct {
					SenderID string `json:"phone_number_id"`
				} `json:"metadata"`
				Messages []struct {
					From      string `json:"from"`
					GroupID   string `json:"group_id"`
					ID        string `json:"id"`
					Type      string `json:"type"`
					Timestamp string `json:"timestamp"`
					Text      struct {
						Body string `json:"body"`
					} `json:"text"`
					Image struct {
						Caption string `json:"caption"`
					} `json:"image"`
				} `json:"messages"`
				Statuses []struct {
					ID        string `json:"id"`
					Status    string `json:"status"`
					Timestamp string `json:"timestamp"`
				} `json:"statuses"`
			} `json:"value"`
		} `json:"changes"`
	} `json:"entry"`
}

func (m *Meta) Decode(raw []byte, signature string, received time.Time) ([]domain.Message, []domain.Receipt, error) {
	if !m.Enabled() {
		return nil, nil, domain.Unavailable
	}
	signed, ok := strings.CutPrefix(signature, "sha256=")
	expected := hmac.New(sha256.New, []byte(m.cfg.AppSecret))
	_, _ = expected.Write(raw)
	actual, err := hex.DecodeString(signed)
	if !ok || err != nil || !hmac.Equal(actual, expected.Sum(nil)) {
		return nil, nil, domain.Forbidden
	}
	var payload webhook
	if json.Unmarshal(raw, &payload) != nil || payload.Object != "whatsapp_business_account" {
		return nil, nil, domain.Invalid
	}
	var messages []domain.Message
	var receipts []domain.Receipt
	for _, entry := range payload.Entry {
		for _, change := range entry.Changes {
			if change.Field != "messages" || change.Value.Metadata.SenderID != m.cfg.SenderID {
				continue
			}
			for _, message := range change.Value.Messages {
				if message.GroupID != "" {
					continue
				}
				when, err := m.providerTime(message.Timestamp, received)
				if err != nil || !providerID(message.ID) || message.Type == "" {
					return nil, nil, domain.Invalid
				}
				phone, err := usecase.NormalizePhone(message.From)
				if err != nil {
					return nil, nil, domain.Invalid
				}
				var text string
				switch message.Type {
				case "text":
					text = message.Text.Body
				case "image":
					text = message.Image.Caption
				}
				messages = append(messages, domain.Message{ID: message.ID, Phone: phone, Kind: message.Type, Text: text, SentAt: when, ReceivedAt: received.UTC()})
			}
			for _, receipt := range change.Value.Statuses {
				switch receipt.Status {
				case "sent", "delivered", "read", "failed":
				default:
					continue
				}
				when, err := m.providerTime(receipt.Timestamp, received)
				if err != nil || !providerID(receipt.ID) {
					return nil, nil, domain.Invalid
				}
				receipts = append(receipts, domain.Receipt{ID: receipt.ID, Status: receipt.Status, At: when})
			}
		}
	}
	return messages, receipts, nil
}
func providerID(s string) bool { return s != "" && len(s) <= 512 && !strings.ContainsRune(s, 0) }
func (m *Meta) providerTime(raw string, received time.Time) (time.Time, error) {
	epoch, err := strconv.ParseInt(raw, 10, 64)
	when := time.Unix(epoch, 0).UTC()
	if err != nil || epoch <= 0 || when.After(received.Add(m.cfg.Skew)) {
		return time.Time{}, domain.Invalid
	}
	return when, nil
}
func (m *Meta) Send(ctx context.Context, phone, text string) (string, error) {
	body := struct {
		Product   string            `json:"messaging_product"`
		Recipient string            `json:"recipient_type"`
		To        string            `json:"to"`
		Type      string            `json:"type"`
		Text      map[string]string `json:"text"`
	}{"whatsapp", "individual", strings.TrimPrefix(phone, "+"), "text", map[string]string{"body": text}}
	data, err := json.Marshal(body)
	if err != nil {
		return "", usecase.RejectedDelivery
	}
	endpoint := fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", m.cfg.Version, m.cfg.SenderID)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(data))
	if err != nil {
		return "", usecase.RejectedDelivery
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.AccessToken)
	req.Header.Set("Content-Type", "application/json")
	response, err := m.client.Do(req)
	if err != nil {
		return "", usecase.AmbiguousDelivery
	}
	defer response.Body.Close()
	switch {
	case response.StatusCode == 429 || response.StatusCode >= 500:
		return "", usecase.RetryDelivery
	case response.StatusCode < 200 || response.StatusCode >= 300:
		return "", usecase.RejectedDelivery
	}
	var accepted struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	err = json.NewDecoder(io.LimitReader(response.Body, 65536)).Decode(&accepted)
	if err != nil || len(accepted.Messages) != 1 || !providerID(accepted.Messages[0].ID) {
		return "", usecase.AmbiguousDelivery
	}
	return accepted.Messages[0].ID, nil
}
