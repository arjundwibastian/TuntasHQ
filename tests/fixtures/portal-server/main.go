// Isolated integration fixture host. Production is cmd/api; this program never uses a live DB.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"tuntashq/internal/app"
	"tuntashq/internal/auth"
	"tuntashq/internal/config"
	"tuntashq/internal/conversations"
	"tuntashq/internal/database"
	"tuntashq/internal/outbox"
	"tuntashq/internal/reporters"
)

type noNetwork struct{}

func (noNetwork) Send(context.Context, string, string) (string, error) {
	return "", &outbox.SendFailure{Category: "permanent", Reason: "fixture_never_calls_meta"}
}
func run() error {
	env, err := config.ReadEnv(".env")
	if err != nil {
		return err
	}
	raw := env["TEST_DATABASE_URL"]
	u, err := url.Parse(raw)
	if err != nil || raw == "" || !strings.HasSuffix(u.Path, "_test") {
		return fmt.Errorf("TEST_DATABASE_URL must name an isolated _test database")
	}
	startup, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	admin, err := database.Open(startup, raw)
	if err != nil {
		return err
	}
	defer admin.Close()
	schema := "browser_" + strings.ReplaceAll(database.UUID(), "-", "")
	if _, err = admin.Exec(startup, "CREATE SCHEMA "+schema); err != nil {
		return fmt.Errorf("PostgreSQL fixture setup blocked; browser-to-Go verification cannot run")
	}
	defer func() {
		cleanup, done := context.WithTimeout(context.Background(), 5*time.Second)
		defer done()
		_, _ = admin.Exec(cleanup, "DROP SCHEMA "+schema+" CASCADE")
	}()
	q := u.Query()
	q.Set("options", "-c search_path="+schema+",public")
	u.RawQuery = q.Encode()
	pool, err := database.Open(startup, u.String())
	if err != nil {
		return err
	}
	defer pool.Close()
	if err = database.Migrate(startup, pool, "src/db/migrations"); err != nil {
		return fmt.Errorf("fixture migration failed")
	}
	cfg := config.Config{Environment: "test", Host: "127.0.0.1", Port: 3000, PortalOrigin: "http://localhost:5173", VerifyToken: "synthetic-verify-token", AppSecret: "synthetic-app-secret", PhoneNumberID: "123", GraphVersion: "v25.0", MaxFutureSkew: 60}
	if port := env["FIXTURE_PORT"]; port != "" {
		if _, err = fmt.Sscan(port, &cfg.Port); err != nil || cfg.Port < 1 || cfg.Port > 65535 {
			return fmt.Errorf("invalid fixture port")
		}
	}
	application, err := app.New(cfg, pool, config.Logger("silent"), app.Options{Sender: noNetwork{}})
	if err != nil {
		return err
	}
	adminID, err := auth.Setup(startup, pool, "admin", "Synthetic-test-password")
	if err != nil {
		return err
	}
	reporter, err := application.Reporters.Create(startup, reporters.Input{DepartmentName: "Akademik", Phone: "+6281234567890", Username: "reporter.migration", Password: "Synthetic-reporter-password", Active: true})
	if err != nil {
		return err
	}
	for i := range 25 {
		label := "Akademik"
		if i%2 == 1 {
			label = "Arsip"
		}
		if _, err = application.Reporters.Update(startup, reporter.ID, reporters.Change{DepartmentName: &label}); err != nil {
			return err
		}
		problem := fmt.Sprintf("Printer migration %02d", i)
		if i == 7 {
			problem = "Masalah Unik-07"
		}
		for _, text := range []string{"/report", problem, "Gedung A"} {
			message := conversations.Incoming{ID: "wamid.fixture." + database.UUID(), Phone: reporter.Phone, ProviderAt: time.Now().Truncate(time.Second), ReceivedAt: time.Now(), Content: conversations.Content{Kind: "text", Text: text}}
			if err = application.Conversations.Receive(startup, message); err != nil {
				return err
			}
		}
		var id string
		if err = pool.QueryRow(startup, "SELECT id FROM tickets ORDER BY created_at DESC,id DESC LIMIT 1").Scan(&id); err != nil {
			return err
		}
		if i%3 == 1 {
			if _, err = application.Tickets.AddAction(startup, id, "PRIVATE fixture work", adminID); err != nil {
				return err
			}
		}
		if i%3 == 2 {
			if _, err = application.Tickets.Resolve(startup, id, "PRIVATE fixture final action", adminID); err != nil {
				return err
			}
		}
	}
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/__migration_fixture__/expire" && r.Method == "POST" {
			// Test-only clock mutation on the generated schema; never present in cmd/api.
			if r.Header.Get("Origin") != cfg.PortalOrigin || r.Header.Get("X-TuntasHQ-Fixture") != "integration-only" {
				w.WriteHeader(403)
				return
			}
			if _, err := pool.Exec(r.Context(), "UPDATE reporter_sessions SET expires_at=clock_timestamp()-interval '1 second'"); err != nil {
				w.WriteHeader(500)
				return
			}
			w.WriteHeader(204)
			return
		}
		application.Handler.ServeHTTP(w, r)
	})
	listener, err := net.Listen("tcp", cfg.Address())
	if err != nil {
		return fmt.Errorf("fixture HTTP port unavailable")
	}
	server := &http.Server{Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 25 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		scanner := bufio.NewScanner(os.Stdin)
		for scanner.Scan() {
			if scanner.Text() == "stop" {
				break
			}
		}
		stop()
	}()
	serving := make(chan error, 1)
	go func() { serving <- server.Serve(listener) }()
	if err = json.NewEncoder(os.Stdout).Encode(struct {
		Ready      bool   `json:"ready"`
		Runtime    string `json:"runtime"`
		ReporterID string `json:"reporterId"`
	}{true, "go", reporter.ID}); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
	case <-serving:
	}
	shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
	defer done()
	if err = server.Shutdown(shutdown); err != nil {
		_ = server.Close()
		return fmt.Errorf("fixture HTTP shutdown failed")
	}
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "Go fixture host failed: "+err.Error())
		os.Exit(1)
	}
}
