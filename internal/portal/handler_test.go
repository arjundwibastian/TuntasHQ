package portal

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
	"time"

	"tuntashq/internal/config"
)

func TestCookieContract(t *testing.T) {
	for _, production := range []bool{false, true} {
		cfg := config.Config{}
		if production {
			cfg.Environment = "production"
		}
		c := cookie(cfg, "synthetic", false)
		if c.Name != "tuntashq_reporter" || c.Path != "/api/portal" || !c.HttpOnly || c.Secure != production || c.Domain != "" || c.MaxAge != 3600 || c.SameSite != http.SameSiteStrictMode {
			t.Fatalf("cookie attributes: %s", c.String())
		}
		clear := cookie(cfg, "", true)
		if clear.Value != "" || !clear.Expires.Equal(time.Unix(0, 0)) || clear.Secure != production || clear.Path != c.Path || !clear.HttpOnly || clear.SameSite != c.SameSite {
			t.Fatal("cookie clear contract changed")
		}
	}
}
func TestPortalDTOAllowlistAndEmptyArrays(t *testing.T) {
	body, err := json.Marshal(Ticket{})
	if err != nil {
		t.Fatal(err)
	}
	var object map[string]json.RawMessage
	if err = json.Unmarshal(body, &object); err != nil {
		t.Fatal(err)
	}
	expected := []string{"id", "reference", "department_name", "problem", "location", "status", "created_at", "updated_at", "resolved_at"}
	if len(object) != len(expected) {
		t.Fatal("ticket field leak")
	}
	for key := range object {
		if !slices.Contains(expected, key) {
			t.Fatalf("unexpected field %s", key)
		}
	}
	if string(object["resolved_at"]) != "null" {
		t.Fatal("resolved_at must be null")
	}
}
func TestPortalQueryCompatibility(t *testing.T) {
	for _, query := range []string{"?limit=101", "?page=0", "?status=Resolved", "?other=1", "?q=%00", "?department=", "?q=a&q=b"} {
		r := httptest.NewRequest("GET", "/api/portal/tickets"+query, nil)
		if _, err := parseQuery(r); err == nil {
			t.Fatalf("invalid query accepted: %s", query)
		}
	}
	r := httptest.NewRequest("GET", "/api/portal/tickets?q=%20Printer%20&department=Akademik&status=open&page=2&limit=12", nil)
	q, err := parseQuery(r)
	if err != nil || q.Page.Page != 2 || q.Limit != 12 || *q.Search != "Printer" {
		t.Fatalf("query contract: %#v %v", q, err)
	}
}
