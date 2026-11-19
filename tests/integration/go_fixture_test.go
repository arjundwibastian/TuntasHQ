//go:build integration

package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/app"
	"tuntashq/internal/auth"
	"tuntashq/internal/config"
	"tuntashq/internal/conversations"
	"tuntashq/internal/database"
	"tuntashq/internal/reporters"
)

const syntheticPassword = "Synthetic-reporter-password"
const syntheticPhone = "+6281234567890"

type sender struct {
	mu       sync.Mutex
	messages []string
	failure  error
}

func (s *sender) Send(_ context.Context, _ string, text string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.failure != nil {
		return "", s.failure
	}
	s.messages = append(s.messages, text)
	return "wamid.out." + database.UUID(), nil
}

type fixture struct {
	ctx         context.Context
	pool        *pgxpool.Pool
	application *app.Application
	time        atomic.Int64
	sender      *sender
	adminID     string
	root        string
}

func root(t *testing.T) string {
	t.Helper()
	path, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err = os.Stat(filepath.Join(path, "TuntasHQ-PRD.md")); err == nil {
			return path
		}
		parent := filepath.Dir(path)
		if parent == path {
			t.Fatal("repository root missing")
		}
		path = parent
	}
}
func newFixture(t *testing.T) *fixture {
	t.Helper()
	repoRoot := root(t)
	env, err := config.ReadEnv(filepath.Join(repoRoot, ".env"))
	if err != nil {
		t.Fatal(err)
	}
	raw := env["TEST_DATABASE_URL"]
	parsed, err := url.Parse(raw)
	if err != nil || raw == "" || !strings.HasSuffix(parsed.Path, "_test") {
		t.Fatal("TEST_DATABASE_URL must name a disposable PostgreSQL database ending in _test; integration tests do not silently skip")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	admin, err := database.Open(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	schema := "test_" + strings.ReplaceAll(database.UUID(), "-", "")
	if _, err = admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatalf("PostgreSQL fixture setup failed: %s", databaseError(err))
	}
	t.Cleanup(func() {
		cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		if _, err := admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Errorf("test schema cleanup failed: %s", databaseError(err))
		}
	})
	query := parsed.Query()
	query.Set("options", "-c search_path="+schema+",public")
	parsed.RawQuery = query.Encode()
	pool, err := database.Open(ctx, parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err = database.Migrate(ctx, pool, filepath.Join(repoRoot, "src/db/migrations")); err != nil {
		t.Fatalf("migrate fixture: %s", databaseError(err))
	}
	f := &fixture{ctx: ctx, pool: pool, sender: &sender{}, root: repoRoot}
	f.time.Store(time.Now().Add(time.Second).UnixMilli())
	cfg := config.Config{Environment: "test", PortalOrigin: "http://localhost:5173", AppSecret: "synthetic-app-secret", VerifyToken: "synthetic-verify-token", PhoneNumberID: "123", GraphVersion: "v25.0", MaxFutureSkew: 60}
	f.application, err = app.New(cfg, pool, config.Logger("silent"), app.Options{Sender: f.sender, Clock: func(context.Context, database.Queryer) (time.Time, error) { return f.now(), nil }})
	if err != nil {
		t.Fatal(err)
	}
	f.adminID, err = auth.Setup(ctx, pool, "admin", "Synthetic-test-password")
	if err != nil {
		t.Fatal(err)
	}
	return f
}
func databaseError(err error) string {
	return fmt.Sprintf("%T (check local PostgreSQL access; no connection credentials printed)", err)
}
func (f *fixture) now() time.Time { return time.UnixMilli(f.time.Load()).UTC() }
func (f *fixture) reporter(t *testing.T, phone string) reporters.Reporter {
	t.Helper()
	r, err := f.application.Reporters.Create(f.ctx, reporters.Input{DepartmentName: "Akademik", Phone: phone, Username: "reporter." + strings.TrimPrefix(phone, "+"), Password: syntheticPassword, Active: true})
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func (f *fixture) message(kind, text string) conversations.Incoming {
	return conversations.Incoming{ID: "wamid.in." + database.UUID(), Phone: syntheticPhone, ProviderAt: f.now().Truncate(time.Second), ReceivedAt: f.now(), Content: conversations.Content{Kind: kind, Text: text}}
}
func (f *fixture) receive(t *testing.T, message conversations.Incoming) {
	t.Helper()
	if err := f.application.Conversations.Receive(f.ctx, message); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) latest(t *testing.T, id string) *conversations.Session {
	t.Helper()
	s, err := (conversations.Repository{DB: f.pool}).Latest(f.ctx, id)
	if err != nil || s == nil {
		t.Fatalf("expected session: %v", err)
	}
	return s
}
func (f *fixture) report(t *testing.T) string {
	t.Helper()
	for _, text := range []string{"/report", "Printer rusak", "Gedung A"} {
		f.receive(t, f.message("text", text))
	}
	list, err := f.application.Tickets.List(f.ctx, structQuery())
	if err != nil || len(list) == 0 {
		t.Fatalf("expected ticket: %v", err)
	}
	return list[0].ID
}
func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.pool.Exec(f.ctx, sql, args...); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) count(t *testing.T, table, where string, args ...any) int {
	t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, "SELECT count(*) FROM "+table+" "+where, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
func (f *fixture) serve(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(f.application.Handler)
	t.Cleanup(server.Close)
	return server
}
func call(t *testing.T, server *httptest.Server, method, path string, body any, headers map[string]string, status int) *httptest.ResponseRecorder {
	t.Helper()
	var text string
	if body != nil {
		bytes, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		text = string(bytes)
	}
	request := httptest.NewRequest(method, path, strings.NewReader(text))
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		request.Header.Set(k, v)
	}
	recorder := httptest.NewRecorder()
	server.Config.Handler.ServeHTTP(recorder, request)
	if recorder.Code != status {
		t.Fatalf("%s %s: status %d, want %d (response withheld to avoid token disclosure)", method, path, recorder.Code, status)
	}
	return recorder
}
func decode[T any](t *testing.T, body []byte) T {
	t.Helper()
	var result T
	if err := json.Unmarshal(body, &result); err != nil {
		t.Fatal(err)
	}
	return result
}
func mutationHeaders() map[string]string {
	return map[string]string{"Origin": "http://localhost:5173", "X-TuntasHQ-Request": "1"}
}
func portalHeaders(token string) map[string]string {
	return map[string]string{"Cookie": "tuntashq_reporter=" + token}
}
func adminHeaders(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}
func boolean(value bool) *bool  { return &value }
func text(value string) *string { return &value }
