package whatsapp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"time"

	"tuntashq/internal/config"
	"tuntashq/internal/outbox"
)

type Client struct {
	config config.Config
	http   *http.Client
}

func NewClient(config config.Config, client *http.Client) *Client {
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	return &Client{config, client}
}
func (c *Client) Send(ctx context.Context, phone, text string) (string, error) {
	if !regexp.MustCompile(`^\+[1-9]\d{7,14}$`).MatchString(phone) {
		return "", &outbox.SendFailure{Category: "permanent", Reason: "invalid_recipient"}
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	payload := struct {
		Product       string `json:"messaging_product"`
		RecipientType string `json:"recipient_type"`
		To            string `json:"to"`
		Type          string `json:"type"`
		Text          struct {
			Body    string `json:"body"`
			Preview bool   `json:"preview_url"`
		} `json:"text"`
	}{Product: "whatsapp", RecipientType: "individual", To: phone[1:], Type: "text"}
	payload.Text.Body = text
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, fmt.Sprintf("https://graph.facebook.com/%s/%s/messages", c.config.GraphVersion, c.config.PhoneNumberID), bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	request.Header.Set("Authorization", "Bearer "+c.config.AccessToken)
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return "", &outbox.SendFailure{Category: "ambiguous", Reason: "transport_outcome_unknown"}
	}
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		category := "permanent"
		if response.StatusCode == 429 || response.StatusCode >= 500 {
			category = "transient"
		}
		return "", &outbox.SendFailure{Category: category, Reason: fmt.Sprintf("meta_http_%d", response.StatusCode)}
	}
	var accepted struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, 64*1024)).Decode(&accepted); err != nil {
		return "", &outbox.SendFailure{Category: "ambiguous", Reason: "invalid_acceptance_response"}
	}
	if len(accepted.Messages) == 0 || accepted.Messages[0].ID == "" {
		return "", &outbox.SendFailure{Category: "ambiguous", Reason: "missing_provider_message_id"}
	}
	return accepted.Messages[0].ID, nil
}
