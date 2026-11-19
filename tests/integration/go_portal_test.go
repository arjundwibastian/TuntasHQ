//go:build integration

package integration

import (
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"

	"tuntashq/internal/auth"
	"tuntashq/internal/database"
	"tuntashq/internal/portal"
	"tuntashq/internal/reporters"
	"tuntashq/internal/validate"
)

func TestPortalHTTPLoginCookiesValidationAndLogout(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	server := f.serve(t)
	for _, path := range []string{"/api/portal/auth/me", "/api/portal/tickets", "/api/portal/tickets/" + database.UUID()} {
		call(t, server, "GET", path, nil, nil, 401)
	}
	call(t, server, "POST", "/api/portal/auth/login", map[string]string{"username": *r.Username, "password": syntheticPassword}, nil, 403)
	login := call(t, server, "POST", "/api/portal/auth/login", map[string]string{"username": " " + strings.ToUpper(*r.Username) + " ", "password": syntheticPassword}, mutationHeaders(), 200)
	account := decode[map[string]json.RawMessage](t, login.Body.Bytes())
	if len(account) != 3 || account["token"] != nil {
		t.Fatal("account DTO leaked internal data")
	}
	cookies := login.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatal("cookie missing")
	}
	cookie := cookies[0]
	if cookie.Name != "tuntashq_reporter" || !cookie.HttpOnly || cookie.Path != "/api/portal" || cookie.SameSite != http.SameSiteStrictMode || cookie.MaxAge != 3600 || cookie.Domain != "" {
		t.Fatal("cookie contract changed")
	}
	headers := portalHeaders(cookie.Value)
	call(t, server, "GET", "/api/portal/auth/me", nil, headers, 200)
	call(t, server, "POST", "/api/portal/auth/login", map[string]string{"username": *r.Username, "password": "wrong"}, mutationHeaders(), 401)
	call(t, server, "POST", "/api/portal/auth/login", map[string]string{"username": "??", "password": syntheticPassword}, mutationHeaders(), 401)
	if f.count(t, "reporter_sessions", "WHERE token_hash=$1", auth.TokenDigest(cookie.Value)) != 1 {
		t.Fatal("raw token/digest incompatibility")
	}
	logoutHeaders := mutationHeaders()
	logoutHeaders["Cookie"] = cookie.String()
	call(t, server, "POST", "/api/portal/auth/logout", nil, headers, 403)
	logout := call(t, server, "POST", "/api/portal/auth/logout", nil, logoutHeaders, 204)
	if logout.Body.Len() != 0 || !strings.Contains(logout.Header().Get("Set-Cookie"), "Expires=Thu, 01 Jan 1970") {
		t.Fatal("logout response changed")
	}
	call(t, server, "POST", "/api/portal/auth/logout", nil, logoutHeaders, 204)
	call(t, server, "GET", "/api/portal/tickets", nil, headers, 401)
}
func TestPortalSafeSharedHistoryAndRoleSeparation(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	other := f.reporter(t, "+6281234567891")
	id := f.report(t)
	if _, err := f.application.Tickets.AddAction(f.ctx, id, "PRIVATE work note", f.adminID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.application.Tickets.Resolve(f.ctx, id, "PRIVATE final fix", f.adminID); err != nil {
		t.Fatal(err)
	}
	_, token, err := f.application.Portal.Login(f.ctx, *other.Username, syntheticPassword)
	if err != nil {
		t.Fatal(err)
	}
	server := f.serve(t)
	detail := call(t, server, "GET", "/api/portal/tickets/"+id, nil, portalHeaders(token), 200)
	object := decode[map[string]json.RawMessage](t, detail.Body.Bytes())
	expected := []string{"id", "reference", "department_name", "problem", "location", "status", "created_at", "updated_at", "resolved_at"}
	keys := []string{}
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	sort.Strings(expected)
	if !reflect.DeepEqual(keys, expected) || strings.Contains(detail.Body.String(), "PRIVATE") {
		t.Fatal("portal field leak")
	}
	page := call(t, server, "GET", "/api/portal/tickets", nil, portalHeaders(token), 200)
	list := decode[portal.List](t, page.Body.Bytes())
	if list.Total != 1 || list.Data[0].Status != "resolved" || len(list.Departments) != 1 {
		t.Fatal("cross-department history changed")
	}
	for _, request := range []struct{ method, path string }{{"GET", "/api/reporters"}, {"PATCH", "/api/reporters/" + r.ID}, {"DELETE", "/api/reporters/" + r.ID}, {"GET", "/api/tickets/" + id}, {"POST", "/api/tickets/" + id + "/actions"}, {"POST", "/api/tickets/" + id + "/resolve"}} {
		headers := portalHeaders(token)
		headers["Authorization"] = "Bearer " + token
		call(t, server, request.method, request.path, nil, headers, 401)
	}
	admin, err := f.application.Auth.Login(f.ctx, "admin", "Synthetic-test-password")
	if err != nil {
		t.Fatal(err)
	}
	call(t, server, "GET", "/api/portal/tickets", nil, adminHeaders(admin.Token), 401)
	if err = f.application.Reporters.Delete(f.ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	call(t, server, "GET", "/api/portal/tickets/"+id, nil, portalHeaders(token), 200)
}
func TestPortalRevocationProvisioningAndRaces(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	_, one, err := f.application.Portal.Login(f.ctx, *r.Username, syntheticPassword)
	if err != nil {
		t.Fatal(err)
	}
	_, two, err := f.application.Portal.Login(f.ctx, *r.Username, syntheticPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{Active: boolean(false)}); err != nil {
		t.Fatal(err)
	}
	for _, token := range []string{one, two} {
		if _, err = f.application.Portal.Authenticate(f.ctx, token); !isStatus(err, 401) {
			t.Fatal("revoked session accepted")
		}
	}
	if _, err = f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{Active: boolean(true)}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, one); !isStatus(err, 401) {
		t.Fatal("reactivation resurrected session")
	}
	_, fresh, err := f.application.Portal.Login(f.ctx, *r.Username, syntheticPassword)
	if err != nil {
		t.Fatal(err)
	}
	f.receive(t, f.message("text", "/report"))
	if _, err = f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{Password: text("Changed-synthetic-password")}); err != nil {
		t.Fatal(err)
	}
	if f.latest(t, r.ID).State != "waiting_problem" {
		t.Fatal("password update changed WhatsApp state")
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, fresh); !isStatus(err, 401) {
		t.Fatal("password update did not revoke")
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var loginToken string
	var loginErr, updateErr error
	go func() {
		defer wg.Done()
		_, loginToken, loginErr = f.application.Portal.Login(f.ctx, *r.Username, "Changed-synthetic-password")
	}()
	go func() {
		defer wg.Done()
		_, updateErr = f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{Active: boolean(false)})
	}()
	wg.Wait()
	if updateErr != nil {
		t.Fatal(updateErr)
	}
	if loginErr == nil {
		if _, err = f.application.Portal.Authenticate(f.ctx, loginToken); !isStatus(err, 401) {
			t.Fatal("login/deactivation race retained authorization")
		}
	}
	if f.count(t, "reporter_sessions", "") != 0 {
		t.Fatal("deactivation raced with session creation")
	}
}
func TestLegacyProvisioningAndFailedUpdateRollback(t *testing.T) {
	f := newFixture(t)
	var id string
	if err := f.pool.QueryRow(f.ctx, "INSERT INTO reporters(department_name,phone) VALUES ('Legacy',$1) RETURNING id", syntheticPhone).Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.receive(t, f.message("text", "/report"))
	if _, err := f.application.Reporters.Update(f.ctx, id, reporters.Change{Username: text("legacy.user")}); !isStatus(err, 400) {
		t.Fatal("partial provisioning accepted")
	}
	r, err := f.application.Reporters.Update(f.ctx, id, reporters.Change{Username: text(" Legacy.User "), Password: text(syntheticPassword)})
	if err != nil || *r.Username != "legacy.user" || r.ID != id {
		t.Fatal("legacy provisioning failed")
	}
	_, token, err := f.application.Portal.Login(f.ctx, "legacy.user", syntheticPassword)
	if err != nil {
		t.Fatal(err)
	}
	other := f.reporter(t, "+6281234567891")
	if _, err = f.application.Reporters.Update(f.ctx, id, reporters.Change{Username: other.Username, Password: text("Rolled-back-password")}); !isStatus(err, 409) {
		t.Fatal("username collision accepted")
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, token); err != nil {
		t.Fatal("failed update committed revocation")
	}
	if _, err = f.application.Reporters.Update(f.ctx, id, reporters.Change{Phone: text("+6281234567892"), DepartmentName: text("Renamed")}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, token); err != nil {
		t.Fatal("phone/label change incorrectly revoked frontend session")
	}
}
func TestPortalFullDatasetSearchFiltersAndPagination(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	for i := range 5 {
		label := "Akademik"
		if i >= 3 {
			label = "Arsip"
		}
		if _, err := f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{DepartmentName: &label}); err != nil {
			t.Fatal(err)
		}
		problem := "Printer"
		if i == 4 {
			problem = `WiFi 100%_down\`
		}
		for _, text := range []string{"/report", problem, "Room A"} {
			f.receive(t, f.message("text", text))
		}
	}
	page := portal.Query{Page: validate.Page{Page: 1, Limit: 2}}
	all, err := f.application.Portal.List(f.ctx, page)
	if err != nil || all.Total != 5 || len(all.Departments) != 2 {
		t.Fatal("list/count/options contract changed")
	}
	page.Page.Page = 2
	second, err := f.application.Portal.List(f.ctx, page)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range all.Data {
		for _, b := range second.Data {
			if a.ID == b.ID {
				t.Fatal("pagination repeated row")
			}
		}
	}
	for _, test := range []struct {
		q    string
		want int
	}{{"PRINTER", 4}, {"%_", 1}, {`\`, 1}, {"' OR 1=1 --", 0}} {
		result, err := f.application.Portal.List(f.ctx, portal.Query{Page: validate.Page{Page: 1, Limit: 10}, Search: &test.q})
		if err != nil || result.Total != test.want {
			t.Fatalf("literal search %q: %d %v", test.q, result.Total, err)
		}
	}
	result, err := f.application.Portal.List(f.ctx, portal.Query{Page: validate.Page{Page: 1, Limit: 10}, Search: text("Printer"), Department: text("Arsip"), Status: text("open")})
	if err != nil || result.Total != 1 || len(result.Departments) != 2 {
		t.Fatal("combined filters or historical options changed")
	}
}
func TestMigrationLedgerOldCredentialsAndExistingTokensSurvive(t *testing.T) {
	f := newFixture(t)
	body, err := os.ReadFile(filepath.Join(f.root, "tests/fixtures/password-vectors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var vectors struct {
		Vectors []struct{ Password, Hash string }
	}
	if err = json.Unmarshal(body, &vectors); err != nil {
		t.Fatal(err)
	}
	vector := vectors.Vectors[0]
	f.exec(t, "UPDATE admins SET password_hash=$1", vector.Hash)
	if _, err = f.application.Auth.Login(f.ctx, "admin", vector.Password); err != nil {
		t.Fatal("original Node admin password rejected")
	}
	var id string
	if err = f.pool.QueryRow(f.ctx, "INSERT INTO reporters(department_name,phone,username,password_hash) VALUES ('Legacy','+6281000000001','legacy.node',$1) RETURNING id", vector.Hash).Scan(&id); err != nil {
		t.Fatal(err)
	}
	oldAdmin, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	oldReporter, err := auth.NewToken()
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, "INSERT INTO admin_sessions(token_hash,admin_id,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour')", auth.TokenDigest(oldAdmin), f.adminID)
	f.exec(t, "INSERT INTO reporter_sessions(token_hash,reporter_id,expires_at) VALUES ($1,$2,clock_timestamp()+interval '1 hour')", auth.TokenDigest(oldReporter), id)
	if _, err = f.application.Auth.Authenticate(f.ctx, "Bearer "+oldAdmin); err != nil {
		t.Fatal("existing admin token rejected")
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, oldReporter); err != nil {
		t.Fatal("existing reporter cookie token rejected")
	}
	if _, _, err = f.application.Portal.Login(f.ctx, "legacy.node", vector.Password); err != nil {
		t.Fatal("original Node reporter password rejected")
	}
	command := exec.CommandContext(f.ctx, "node", "--import", "tsx", "scripts/migrate.ts")
	command.Dir = f.root
	command.Env = append(os.Environ(), "DATABASE_URL="+f.pool.Config().ConnString())
	if err = command.Run(); err != nil {
		t.Fatal("original Node migrator could not recognize the Go ledger; diagnostic credentials withheld")
	}
	if err = database.Migrate(f.ctx, f.pool, filepath.Join(f.root, "src/db/migrations")); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "schema_migrations", "") != 2 {
		t.Fatal("migration ledger diverged")
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, oldReporter); err != nil {
		t.Fatal("migration invalidated existing session")
	}
	f.exec(t, "UPDATE schema_migrations SET checksum='changed' WHERE name='002_reporter_portal.sql'")
	if err = database.Migrate(f.ctx, f.pool, filepath.Join(f.root, "src/db/migrations")); err == nil {
		t.Fatal("changed applied migration accepted")
	}
}
