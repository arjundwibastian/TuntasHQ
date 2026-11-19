package app

import (
	"bytes"
	"net/http/httptest"
	"testing"

	"tuntashq/internal/config"
)

func TestHTTPBoundaryWithoutDatabase(t *testing.T) {
	cfg := config.Config{Environment: "test", PortalOrigin: "http://localhost:5173", VerifyToken: "synthetic-verify-token", AppSecret: "synthetic-app-secret", PhoneNumberID: "123", GraphVersion: "v25.0", MaxFutureSkew: 60}
	application, err := New(cfg, nil, config.Logger("silent"), Options{})
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		method, path, body string
		status             int
	}{
		{"GET", "/health", "", 200},
		{"GET", "/health/", "", 200},
		{"GET", "/api/reporters", "", 401},
		{"GET", "/api/portal/tickets/", "", 401},
		{"GET", "/api/portal/auth/me", "", 401},
		{"POST", "/api/portal/auth/login", `{}`, 403},
		// Express's API JSON parser runs before Origin/auth middleware.
		{"POST", "/api/portal/auth/login", `{`, 400},
		{"POST", "/api/portal/auth/login", `null`, 400},
		{"POST", "/api/portal/auth/login", `[]`, 403},
		{"POST", "/api/auth/login", `{`, 400},
		{"POST", "/api/reporters", `{`, 400},
		{"POST", "/webhooks/whatsapp", `{}`, 401},
		{"PATCH", "/api/tickets/00000000-0000-0000-0000-000000000000", `{}`, 401},
		{"GET", "/webhooks/whatsapp?hub.mode=subscribe&hub.verify_token=synthetic-verify-token&hub.challenge=00123", "", 200},
	}
	for _, test := range cases {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			r := httptest.NewRequest(test.method, test.path, bytes.NewBufferString(test.body))
			if test.body != "" {
				r.Header.Set("Content-Type", "application/json")
			}
			w := httptest.NewRecorder()
			application.Handler.ServeHTTP(w, r)
			if w.Code != test.status {
				t.Fatalf("status %d: %s", w.Code, w.Body.String())
			}
			if w.Header().Get("Cache-Control") != "no-store" {
				t.Fatal("sensitive response cacheable")
			}
		})
	}
}
