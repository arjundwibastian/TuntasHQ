package whatsapp

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"tuntashq/internal/config"
	"tuntashq/internal/outbox"
)

type transport func(*http.Request) (*http.Response, error)

func (f transport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestMetaClientAcceptanceAndFailureBoundaries(t *testing.T) {
	cfg := config.Config{GraphVersion: "v25.0", PhoneNumberID: "123", AccessToken: "synthetic-access"}
	for _, status := range []int{200, 400, 401, 429, 503} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			client := NewClient(cfg, &http.Client{Transport: transport(func(r *http.Request) (*http.Response, error) {
				if r.URL.String() != "https://graph.facebook.com/v25.0/123/messages" || r.Header.Get("Authorization") != "Bearer synthetic-access" {
					t.Fatal("provider contract changed")
				}
				body, _ := io.ReadAll(r.Body)
				if !strings.Contains(string(body), `"to":"6281234567890"`) || strings.Contains(string(body), "media") {
					t.Fatal("invalid provider payload")
				}
				return &http.Response{StatusCode: status, Body: io.NopCloser(strings.NewReader(`{"messages":[{"id":"wamid.synthetic"}]}`))}, nil
			})})
			id, err := client.Send(context.Background(), "+6281234567890", "Hello")
			if status == 200 {
				if err != nil || id != "wamid.synthetic" {
					t.Fatal("valid provider acceptance rejected")
				}
				return
			}
			var failure *outbox.SendFailure
			if !errors.As(err, &failure) {
				t.Fatal("failure not classified")
			}
			expected := "permanent"
			if status == 429 || status >= 500 {
				expected = "transient"
			}
			if failure.Category != expected {
				t.Fatal("retry category changed")
			}
		})
	}
	client := NewClient(cfg, &http.Client{Transport: transport(func(*http.Request) (*http.Response, error) { return nil, errors.New("private transport error") })})
	_, err := client.Send(context.Background(), "+6281234567890", "Hello")
	var failure *outbox.SendFailure
	if !errors.As(err, &failure) || failure.Category != "ambiguous" || strings.Contains(failure.Reason, "private") {
		t.Fatal("ambiguous transport may leak details or duplicate")
	}
}
