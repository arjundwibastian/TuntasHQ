package apihttp

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tuntashq/internal/domain"
	"tuntashq/internal/dto"
	"tuntashq/internal/handler"
	"tuntashq/internal/middleware"
	"tuntashq/internal/usecase"
)

type identity struct{ loggedOut string }

func (i *identity) Login(_ context.Context, in usecase.LoginInput) (usecase.LoginOutput, error) {
	if in.Username != "reporter" || in.Password != "secret" {
		return usecase.LoginOutput{}, domain.Unauthorized
	}
	return usecase.LoginOutput{Actor: domain.Actor{ID: "reporter-id", Username: "reporter", Department: "Akademik"}, Token: "reporter-token", ExpiresAt: time.Now().Add(time.Hour)}, nil
}
func (i *identity) Logout(_ context.Context, token string) error { i.loggedOut = token; return nil }
func (i *identity) AdminLogout(context.Context, string) error    { return nil }
func (i *identity) Actor(_ context.Context, portal bool, token string) (domain.Actor, error) {
	if portal && token == "reporter-token" && token != i.loggedOut {
		return domain.Actor{ID: "reporter-id", Username: "reporter", Department: "Akademik"}, nil
	}
	if !portal && token == "admin-token" {
		return domain.Actor{ID: "admin-id"}, nil
	}
	return domain.Actor{}, domain.Unauthorized
}

type history struct{}

func (history) List(_ context.Context, actor domain.Actor, f usecase.TicketFilter, portal bool) (usecase.TicketList, error) {
	if !portal || actor.ID != "reporter-id" || f.Query != "%" || f.Page.Number != 2 {
		return usecase.TicketList{}, domain.Invalid
	}
	return usecase.TicketList{Total: 4, Departments: []string{"Perpustakaan"}}, nil
}
func (history) PortalDetail(_ context.Context, actor domain.Actor, id string) (domain.Ticket, error) {
	if actor.ID != "reporter-id" || id != "ticket-id" {
		return domain.Ticket{}, domain.Missing
	}
	return domain.Ticket{ID: id, Reference: "THQ-01", Department: "Perpustakaan", Problem: "Printer", ReporterID: new(string), Status: domain.Open, CreatedAt: time.Now()}, nil
}
func (history) AdminDetail(context.Context, domain.Actor, string) (usecase.TicketDetail, error) {
	return usecase.TicketDetail{}, domain.Missing
}
func (history) PortalSubmit(_ context.Context, actor domain.Actor, problem, location, key string) (domain.Ticket, bool, error) {
	if actor.ID != "reporter-id" || problem != "Printer" || location != "Lab" {
		return domain.Ticket{}, false, domain.Invalid
	}
	return domain.Ticket{ID: "ticket-id", Reference: "THQ-01", Problem: problem, Location: location, Source: domain.WebSource}, key == "", nil
}
func (history) Update(_ context.Context, actor domain.Actor, id string, fields usecase.TicketFields) (domain.Ticket, error) {
	if actor.ID != "admin-id" || id != "ticket-id" || fields.Location == nil {
		return domain.Ticket{}, domain.Invalid
	}
	return domain.Ticket{ID: id, Location: *fields.Location}, nil
}
func (history) Delete(_ context.Context, actor domain.Actor, id string) error {
	if actor.ID != "admin-id" || id != "ticket-id" {
		return domain.Invalid
	}
	return nil
}
func (history) Action(context.Context, usecase.ActionInput, usecase.ActionOperation) (domain.Action, error) {
	return domain.Action{}, domain.Conflict
}
func TestPortalWireContractAndScope(t *testing.T) {
	const origin = "https://portal.example"
	fake := &identity{}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	fail := handler.Errors(logger)
	router := NewRouter(handler.NewAuth(fake, fail, true), &handler.ReporterHandler{}, handler.NewTickets(history{}, fail), &handler.WebhookHandler{}, fake, func(context.Context) error { return nil }, RouterOptions{Origin: origin, Secure: true}, logger)
	request := func(method, path, body, requestOrigin, bearer string, cookie *http.Cookie) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if requestOrigin != "" {
			req.Header.Set("Origin", requestOrigin)
			req.Header.Set("X-TuntasHQ-Request", "1")
		}
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		router.ServeHTTP(w, req)
		return w
	}
	credentials := `{"username":"reporter","password":"secret"}`
	if w := request("POST", "/api/portal/auth/login", credentials, "https://other.example", "", nil); w.Code != 403 {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("POST", "/api/portal/auth/login", `{"username":null}`, origin, "", nil); w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("GET", "/api/portal/auth/me", "", "", "admin-token", nil); w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
	login := request("POST", "/api/portal/auth/login", credentials, origin, "", nil)
	if login.Code != 200 || !strings.Contains(login.Body.String(), `"data":{"id":"reporter-id"`) || strings.Contains(login.Body.String(), "reporter-token") {
		t.Fatal(login.Code, login.Body)
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("session cookie missing")
	}
	cookie := cookies[0]
	if cookie.Name != middleware.CookieName || cookie.Path != "/api/portal" || !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 3600 || cookie.Domain != "" {
		t.Fatal("incorrect cookie attributes")
	}
	if w := request("GET", "/api/tickets/ticket-id", "", "", "", cookie); w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("GET", "/api/portal/tickets?page=0", "", "", "", cookie); w.Code != 400 {
		t.Fatal(w.Code, w.Body)
	}
	list := request("GET", "/api/portal/tickets?page=2&q=%25", "", "", "", cookie)
	var content dto.PortalList
	if list.Code != 200 || json.Unmarshal(list.Body.Bytes(), &content) != nil || content.Meta.Page != 2 || content.Meta.Limit != 20 || content.Meta.Total != 4 || content.Data == nil || len(content.Data) > 0 || len(content.Meta.Departments) != 1 {
		t.Fatal(list.Code, list.Body)
	}
	detail := request("GET", "/api/portal/tickets/ticket-id", "", "", "", cookie)
	if detail.Code != 200 || strings.Contains(detail.Body.String(), "reporter_id") || !strings.Contains(detail.Body.String(), `"resolved_at":null`) || !strings.Contains(detail.Body.String(), "Perpustakaan") {
		t.Fatal(detail.Code, detail.Body)
	}
	if w := request("POST", "/api/portal/tickets/ticket-id/resolve", "", "", "", cookie); w.Code != 404 {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("POST", "/api/portal/tickets/ticket-id", "", "", "", cookie); w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
		t.Fatal(w.Code, w.Body)
	}
	const report = `{"problem":"Printer","location":"Lab"}`
	if w := request("POST", "/api/portal/tickets", report, origin, "admin-token", nil); w.Code != 401 {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("POST", "/api/portal/tickets", report, "https://other.example", "", cookie); w.Code != 403 {
		t.Fatal(w.Code, w.Body)
	}
	for _, body := range []string{`{"problem":"Printer"}`, `{"problem":"Printer","location":"Lab","status":"resolved"}`, `{"problem":"Printer","location":"Lab","department_name":"Other"}`} {
		if w := request("POST", "/api/portal/tickets", body, origin, "", cookie); w.Code != 400 {
			t.Fatal(w.Code, w.Body)
		}
	}
	created := request("POST", "/api/portal/tickets", report, origin, "", cookie)
	if created.Code != 201 || created.Header().Get("Location") != "/api/portal/tickets/ticket-id" || !strings.Contains(created.Body.String(), `"source":"web"`) {
		t.Fatal(created.Code, created.Body)
	}
	for _, method := range []string{"PATCH", "DELETE"} {
		if w := request(method, "/api/portal/tickets/ticket-id", "", origin, "", cookie); w.Code != 405 {
			t.Fatal(w.Code, w.Body)
		}
		if w := request(method, "/api/tickets/ticket-id", "", origin, "", cookie); w.Code != 401 {
			t.Fatal(w.Code, w.Body)
		}
	}
	if w := request("PATCH", "/api/tickets/ticket-id", `{"location":"Lab 2"}`, "", "admin-token", nil); w.Code != 200 || !strings.Contains(w.Body.String(), "Lab 2") {
		t.Fatal(w.Code, w.Body)
	}
	if w := request("DELETE", "/api/tickets/ticket-id", "", "", "admin-token", nil); w.Code != 204 {
		t.Fatal(w.Code, w.Body)
	}
	logout := request("POST", "/api/portal/auth/logout", "", origin, "", cookie)
	if logout.Code != 204 || logout.Body.Len() != 0 || logout.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal(logout.Code, logout.Body)
	}
	if w := request("GET", "/api/portal/auth/me", "", "", "", cookie); w.Code != 401 || w.Result().Cookies()[0].MaxAge != -1 {
		t.Fatal(w.Code, w.Body)
	}
}
