package db

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"tuntashq/internal/domain"
	"tuntashq/internal/usecase"
	"tuntashq/migrations"
)

type fixture struct {
	t         *testing.T
	ctx       context.Context
	pool      *pgxpool.Pool
	store     *Store
	auth      *usecase.Auth
	reporting *usecase.Reporting
	reporters *usecase.Reporters
	tickets   *usecase.Tickets
	admin     domain.Actor
	reporter  domain.Reporter
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		if os.Getenv("REQUIRE_POSTGRES_TESTS") == "1" {
			t.Fatal("TEST_DATABASE_URL is required")
		}
		t.Skip("set TEST_DATABASE_URL to a separate PostgreSQL database ending in _test")
	}
	conf, err := pgxpool.ParseConfig(url)
	if err != nil || !strings.HasSuffix(conf.ConnConfig.Database, "_test") {
		t.Fatal("TEST_DATABASE_URL must select a separate database ending in _test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	t.Cleanup(cancel)
	master, err := pgxpool.NewWithConfig(ctx, conf)
	if err != nil {
		t.Fatal("cannot open test PostgreSQL pool")
	}
	t.Cleanup(master.Close)
	var schema string
	if err := master.QueryRow(ctx, "SELECT 'rebuild_'||replace(gen_random_uuid()::text,'-','')").Scan(&schema); err != nil {
		t.Fatalf("cannot connect to test PostgreSQL (%s)", sanitizedConnectError(err))
	}
	qualified := pgx.Identifier{schema}.Sanitize()
	if _, err := master.Exec(ctx, "CREATE SCHEMA "+qualified); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		cleanup, end := context.WithTimeout(context.Background(), 5*time.Second)
		defer end()
		if _, err := master.Exec(cleanup, "DROP SCHEMA "+qualified+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	testConf := conf.Copy()
	testConf.ConnConfig.RuntimeParams["search_path"] = schema
	testConf.ConnConfig.RuntimeParams["statement_timeout"] = "8000"
	pool, err := pgxpool.NewWithConfig(ctx, testConf)
	if err != nil {
		t.Fatal("cannot open isolated schema pool")
	}
	t.Cleanup(pool.Close)
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err = migrations.Apply(ctx, pool); err != nil {
		t.Fatal("reapply migrations:", err)
	}
	if err = migrations.Check(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := New(pool)
	auth, err := usecase.NewAuth(store)
	if err != nil {
		t.Fatal(err)
	}
	if err = auth.Setup(ctx, "admin", "integration-admin-only"); err != nil {
		t.Fatal(err)
	}
	login, err := auth.Login(ctx, usecase.LoginInput{Username: "admin", Password: "integration-admin-only"})
	if err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, ctx: ctx, pool: pool, store: store, auth: auth, reporting: usecase.NewReporting(store), reporters: usecase.NewReporters(store), tickets: usecase.NewTickets(store), admin: login.Actor}
	f.reporter = f.createReporter("Akademik", "+6281234567890", "akademik")
	return f
}
func sanitizedConnectError(err error) string {
	for _, text := range []string{"permission denied", "forbidden by its access permissions", "connection refused", "timeout", "password authentication failed", "does not exist"} {
		if strings.Contains(strings.ToLower(err.Error()), text) {
			return text
		}
	}
	return fmt.Sprintf("%T", err)
}
func ptr[T any](v T) *T { return &v }
func (f *fixture) createReporter(department, phone, username string) domain.Reporter {
	f.t.Helper()
	r, err := f.reporters.Create(f.ctx, usecase.ReporterInput{Actor: f.admin, Change: usecase.ReporterChange{Department: &department, Phone: &phone, Username: &username, Password: ptr("integration-reporter-only")}})
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}
func (f *fixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.pool.Exec(f.ctx, query, args...); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(f.ctx, query, args...).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}
func (f *fixture) message(id, phone, kind, text string, at time.Time) domain.Message {
	return domain.Message{ID: id, Phone: phone, Kind: kind, Text: text, SentAt: at, ReceivedAt: time.Now()}
}
func (f *fixture) receive(message domain.Message) {
	f.t.Helper()
	if err := f.reporting.Receive(f.ctx, message); err != nil {
		f.t.Fatal(err)
	}
}
func (f *fixture) report(id string, r domain.Reporter, problem string) domain.Ticket {
	f.t.Helper()
	now := time.Now().UTC().Truncate(time.Second)
	for i, text := range []string{"/report", problem, "Gedung A"} {
		f.receive(f.message(fmt.Sprintf("%s-%d", id, i), r.Phone, "text", text, now))
	}
	var ticket domain.Ticket
	err := f.pool.QueryRow(f.ctx, "SELECT id,reference,department_name FROM tickets WHERE session_id=(SELECT session_id FROM incoming_events WHERE provider_message_id=$1)", id+"-2").Scan(&ticket.ID, &ticket.Reference, &ticket.Department)
	if err != nil {
		f.t.Fatal(err)
	}
	return ticket
}
func TestPostgresWebAndWhatsAppIntakeAndAdminManagement(t *testing.T) {
	f := newFixture(t)
	web, err := f.reporters.Create(f.ctx, usecase.ReporterInput{Actor: f.admin, Change: usecase.ReporterChange{
		Department: ptr("Perpustakaan"), Username: ptr("web-only"), Password: ptr("web-reporter-test-only"),
	}})
	if err != nil || web.Phone != "" {
		t.Fatal("create web-only reporter:", web, err)
	}
	login, err := f.auth.Login(f.ctx, usecase.LoginInput{Username: "web-only", Password: "web-reporter-test-only", Reporter: true})
	if err != nil {
		t.Fatal(err)
	}
	actor := login.Actor
	actor.Department = "Changed client value"
	const key = "00000000-0000-4000-8000-000000000009"
	type submission struct {
		ticket  domain.Ticket
		created bool
		err     error
	}
	submissions := make(chan submission, 2)
	for range 2 {
		go func() {
			ticket, created, err := f.tickets.PortalSubmit(f.ctx, actor, "  Printer error  ", " Lab ", key)
			submissions <- submission{ticket, created, err}
		}()
	}
	first, second := <-submissions, <-submissions
	webTicket := first.ticket
	if first.err != nil || second.err != nil || first.created == second.created || webTicket.ID != second.ticket.ID {
		t.Fatal("web retries did not replay a single ticket:", first, second)
	}
	if webTicket.Source != domain.WebSource || webTicket.Status != domain.Open || webTicket.Department != web.Department ||
		webTicket.Problem != "Printer error" || webTicket.Location != "Lab" || f.count("SELECT count(*) FROM outgoing_messages") != 0 {
		t.Fatal("web ticket did not preserve reporter identity and channel:", webTicket)
	}

	wa := f.report("whatsapp-intake", f.reporter, "Network issue")
	list, err := f.tickets.List(f.ctx, actor, usecase.TicketFilter{Page: usecase.Page{Number: 1, Limit: 10}}, true)
	if err != nil || list.Total != 2 || len(list.Items) != 2 || list.Items[0].Source != domain.WhatsAppSource || list.Items[1].Source != domain.WebSource {
		t.Fatal("shared history did not include both channels:", list, err)
	}
	changed, err := f.tickets.Update(f.ctx, f.admin, webTicket.ID, usecase.TicketFields{Location: ptr("Room 12")})
	if err != nil || changed.Location != "Room 12" || changed.Problem != webTicket.Problem || changed.ReporterID == nil || *changed.ReporterID != web.ID {
		t.Fatal("admin did not update the ticket:", changed, err)
	}
	if _, err = f.tickets.Action(f.ctx, usecase.ActionInput{Actor: f.admin, TicketID: wa.ID, Details: "Reconnected"}, usecase.Resolve); err != nil {
		t.Fatal(err)
	}
	if err = f.tickets.Delete(f.ctx, f.admin, wa.ID); err != nil {
		t.Fatal("delete resolved ticket:", err)
	}
	if _, err = f.tickets.AdminDetail(f.ctx, f.admin, wa.ID); !errors.Is(err, domain.Missing) {
		t.Fatal("deleted ticket still visible to admin:", err)
	}
	if f.count("SELECT count(*) FROM ticket_actions WHERE ticket_id=$1 AND kind='final'", wa.ID) != 1 ||
		f.count("SELECT count(*) FROM outgoing_messages WHERE ticket_id=$1 AND state='cancelled'", wa.ID) != 1 {
		t.Fatal("ticket deletion did not retain final action and cancel the pending acknowledgment")
	}
	if err = f.tickets.Delete(f.ctx, f.admin, webTicket.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = f.tickets.PortalDetail(f.ctx, actor, webTicket.ID); !errors.Is(err, domain.Missing) {
		t.Fatal("deleted ticket still visible to reporter:", err)
	}
	if _, _, err = f.tickets.PortalSubmit(f.ctx, actor, "Printer error", "Lab", key); !errors.Is(err, domain.Missing) {
		t.Fatal("retry revived a deleted ticket:", err)
	}
	list, err = f.tickets.List(f.ctx, actor, usecase.TicketFilter{Page: usecase.Page{Number: 1, Limit: 10}}, true)
	if err != nil || list.Total != 0 || len(list.Items) != 0 || len(list.Departments) != 0 {
		t.Fatal("deleted tickets are still in history:", list, err)
	}
}

func TestPostgresReportRollbackDuplicateCancellationAndRetention(t *testing.T) {
	f := newFixture(t)
	phone := f.reporter.Phone
	other := f.createReporter("Akademik", "+6281234567891", "akademik-2")
	now := time.Now().UTC().Truncate(time.Second)
	f.receive(f.message("unknown", "+6281234567898", "text", "/report", now))
	if f.count("SELECT count(*) FROM outgoing_messages") != 0 {
		t.Fatal("unknown sender got outgoing work")
	}
	start := f.message("start", phone, "text", "/report", now)
	f.receive(start)
	f.receive(start)
	f.receive(f.message("other", other.Phone, "text", "/report", now))
	f.receive(f.message("cancel", other.Phone, "text", "/cancel", now))
	f.receive(f.message("audio", phone, "audio", "ignored", now.Add(time.Second)))
	f.receive(f.message("stale", phone, "text", "ignore stale answer", now))
	f.receive(f.message("problem", phone, "image", "Printer 100%_black", now.Add(time.Second)))
	f.exec(`CREATE FUNCTION fail_ack() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
   IF NEW.purpose='acknowledgment' THEN RAISE EXCEPTION 'fixture reject'; END IF; RETURN NEW;
  END $$;
  CREATE TRIGGER fail_ack BEFORE INSERT ON outgoing_messages FOR EACH ROW EXECUTE FUNCTION fail_ack();`)
	location := f.message("location", phone, "text", "Ruang A", now.Add(time.Second))
	if err := f.reporting.Receive(f.ctx, location); err == nil {
		t.Fatal("injected outbox failure committed")
	}
	if f.count("SELECT count(*) FROM tickets") != 0 || f.count("SELECT count(*) FROM incoming_events WHERE provider_message_id='location'") != 0 || f.count("SELECT count(*) FROM reporting_sessions WHERE state='waiting_location' AND reporter_id=$1", f.reporter.ID) != 1 {
		t.Fatal("transaction did not roll back all submission writes")
	}
	f.exec("DROP TRIGGER fail_ack ON outgoing_messages")
	const repeats = 8
	var group sync.WaitGroup
	errs := make(chan error, repeats)
	for i := 0; i < repeats; i++ {
		group.Go(func() { errs <- f.reporting.Receive(f.ctx, location) })
	}
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	ticketCount := f.count("SELECT count(*) FROM tickets")
	acknowledgmentCount := f.count("SELECT count(*) FROM outgoing_messages WHERE purpose='acknowledgment'")
	cancelledPromptCount := f.count("SELECT count(*) FROM outgoing_messages WHERE reporter_id=$1 AND purpose='prompt' AND state='cancelled'", other.ID)
	if ticketCount != 1 || acknowledgmentCount != 1 || cancelledPromptCount != 1 {
		t.Fatalf("expected one ticket, one acknowledgment and one cancelled prompt, got %d, %d and %d", ticketCount, acknowledgmentCount, cancelledPromptCount)
	}
	result, err := f.tickets.List(f.ctx, domain.Actor{ID: other.ID, Role: domain.ReporterRole}, usecase.TicketFilter{Query: "%_", Page: usecase.Page{Number: 1, Limit: 20}}, true)
	if err != nil || result.Total != 1 || len(result.Items) != 1 || result.Items[0].ReporterID != nil {
		t.Fatalf("literal search or cross-reporter projection %v %v", result, err)
	}
	ticket := result.Items[0]
	if _, err := f.tickets.Action(f.ctx, usecase.ActionInput{Actor: f.admin, TicketID: ticket.ID, Details: "Updated drivers"}, usecase.Add); err != nil {
		t.Fatal(err)
	}
	if _, err := f.reporters.Update(f.ctx, usecase.ReporterInput{Actor: f.admin, ID: f.reporter.ID, Change: usecase.ReporterChange{Department: ptr("Renamed"), Phone: ptr("+6281234567892")}}); err != nil {
		t.Fatal(err)
	}
	if err := f.reporters.Delete(f.ctx, f.admin, f.reporter.ID); err != nil {
		t.Fatal(err)
	}
	detail, err := f.tickets.AdminDetail(f.ctx, f.admin, ticket.ID)
	if err != nil || detail.Ticket.ReporterID != nil || detail.Ticket.Department != "Akademik" || len(detail.Actions) != 1 {
		t.Fatalf("retention %+v %v", detail, err)
	}
}
func TestPostgresExpiryArbitrationAndStaleRevision(t *testing.T) {
	f := newFixture(t)
	phone := f.reporter.Phone
	f.exec("UPDATE reporters SET phone_bound_at=clock_timestamp()-interval '30 minutes' WHERE id=$1", f.reporter.ID)
	start := time.Now().UTC().Truncate(time.Second).Add(-9 * time.Minute)
	f.receive(f.message("begin", phone, "text", "/report", start))
	var earlier usecase.DueDraft
	if err := f.pool.QueryRow(f.ctx, "SELECT id,reporter_id,revision FROM reporting_sessions").Scan(&earlier.ID, &earlier.ReporterID, &earlier.Revision); err != nil {
		t.Fatal(err)
	}
	f.receive(f.message("before", phone, "text", "Printer", time.Now().Truncate(time.Second)))
	if err := f.store.ExpireLocked(f.ctx, earlier, func(c usecase.Conversation) error {
		if c.Draft().Revision == earlier.Revision || c.Draft().State != domain.Location || !c.Clock().Before(c.Draft().ExpiresAt) {
			return errors.New("unexpected reloaded draft")
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	f.exec(`WITH now AS (SELECT clock_timestamp() AS t)
   UPDATE reporting_sessions SET last_user_message_at=now.t-interval '11 minutes',expires_at=now.t-interval '1 minute'
   FROM now WHERE id=$1`, earlier.ID)
	var group sync.WaitGroup
	errs := make(chan error, 2)
	group.Go(func() { _, err := f.reporting.ExpireBatch(f.ctx, 20); errs <- err })
	group.Go(func() {
		errs <- f.reporting.Receive(f.ctx, f.message("late", phone, "text", "Ruang A", time.Now().Truncate(time.Second)))
	})
	group.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if f.count("SELECT count(*) FROM tickets") != 0 || f.count("SELECT count(*) FROM outgoing_messages WHERE purpose='expiration'") != 1 || f.count("SELECT count(*) FROM reporting_sessions WHERE state='expired'") != 1 {
		t.Fatal("timeout race revived a draft or duplicated work")
	}
	f.report("replacement", f.reporter, "Printer new")
	var sendCount int
	outbox := usecase.NewOutbox(f.store, sendFunc(func(context.Context, string, string) (string, error) {
		sendCount++
		return fmt.Sprintf("provider-%d", sendCount), nil
	}))
	for i := 0; i < 20; i++ {
		worked, err := outbox.DispatchOne(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	if sendCount != 1 || f.count("SELECT count(*) FROM outgoing_messages WHERE purpose='expiration' AND state='cancelled'") != 1 {
		t.Fatal("stale work sent after replacement")
	}
}

type sendFunc func(context.Context, string, string) (string, error)

func (fn sendFunc) Send(ctx context.Context, phone, body string) (string, error) {
	return fn(ctx, phone, body)
}
func TestPostgresConcurrentResolutionAndFinalProtection(t *testing.T) {
	f := newFixture(t)
	ticket := f.report("report", f.reporter, "Printer")
	in := usecase.ActionInput{Actor: f.admin, TicketID: ticket.ID, Details: "Changed cable; tested a print"}
	if _, err := f.tickets.Action(f.ctx, usecase.ActionInput{Actor: f.admin, TicketID: ticket.ID, Details: "  "}, usecase.Resolve); !errors.Is(err, domain.Invalid) {
		t.Fatal("blank resolution returned", err)
	}
	f.exec(`CREATE FUNCTION break_resolve() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN
  IF NEW.status='resolved' THEN RAISE EXCEPTION 'fixture failure'; END IF; RETURN NEW;
  END $$;
  CREATE TRIGGER break_resolve BEFORE UPDATE ON tickets FOR EACH ROW EXECUTE FUNCTION break_resolve();`)
	if _, err := f.tickets.Action(f.ctx, in, usecase.Resolve); err == nil {
		t.Fatal("resolution unexpectedly committed")
	}
	if f.count("SELECT count(*) FROM ticket_actions") != 0 || f.count("SELECT count(*) FROM tickets WHERE status='open'") != 1 {
		t.Fatal("partial resolution")
	}
	f.exec("DROP TRIGGER break_resolve ON tickets")
	work, err := f.tickets.Action(f.ctx, in, usecase.Add)
	if err != nil || f.count("SELECT count(*) FROM tickets WHERE status='in_progress'") != 1 {
		t.Fatal("ordinary action did not move ticket", err)
	}
	var group sync.WaitGroup
	var count int
	results := make(chan error, 10)
	for i := 0; i < 10; i++ {
		group.Go(func() { _, err := f.tickets.Action(f.ctx, in, usecase.Resolve); results <- err })
	}
	group.Wait()
	close(results)
	for err := range results {
		if err == nil {
			count++
		} else if !errors.Is(err, domain.Conflict) {
			t.Fatal(err)
		}
	}
	if count != 1 || f.count("SELECT count(*) FROM ticket_actions WHERE kind='final'") != 1 {
		t.Fatal("multiple resolution writes")
	}
	detail, err := f.tickets.AdminDetail(f.ctx, f.admin, ticket.ID)
	if err != nil || detail.Ticket.Status != domain.Resolved || detail.Ticket.ResolvedAt == nil {
		t.Fatalf("resolution not persisted: %v %v", detail, err)
	}
	final := detail.Actions[1]
	in.ActionID = final.ID
	if _, err := f.tickets.Action(f.ctx, in, usecase.Remove); !errors.Is(err, domain.Conflict) {
		t.Fatal("final action deletion", err)
	}
	if _, err := f.tickets.Action(f.ctx, in, usecase.Add); !errors.Is(err, domain.Conflict) {
		t.Fatal("post-resolution creation", err)
	}
	if _, err := f.tickets.Action(f.ctx, in, usecase.Edit); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(f.ctx, "UPDATE ticket_actions SET kind='ordinary' WHERE id=$1", final.ID); err == nil {
		t.Fatal("database accepted action retyping")
	}
	in.ActionID = work.ID
	if _, err := f.tickets.Action(f.ctx, in, usecase.Remove); err != nil {
		t.Fatal(err)
	}
	direct := f.report("second", f.reporter, "New printer")
	in.TicketID = direct.ID
	if _, err := f.tickets.Action(f.ctx, in, usecase.Resolve); err != nil {
		t.Fatal("open to resolved transition", err)
	}
}
func TestPostgresPortalRevocationExpiryAndAdminIsolation(t *testing.T) {
	f := newFixture(t)
	login := func() usecase.LoginOutput {
		result, err := f.auth.Login(f.ctx, usecase.LoginInput{Reporter: true, Username: " AKADEMIK ", Password: "integration-reporter-only"})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	a := login()
	if f.count("SELECT count(*) FROM reporter_sessions WHERE token_hash=$1", usecase.TokenDigest(a.Token)) != 1 || f.count("SELECT count(*) FROM reporter_sessions WHERE token_hash=$1", a.Token) != 0 {
		t.Fatal("session token not hashed")
	}
	if _, err := f.auth.Actor(f.ctx, false, a.Token); !errors.Is(err, domain.Unauthorized) {
		t.Fatal("reporter cookie authenticated admin", err)
	}
	f.exec("UPDATE reporter_sessions SET expires_at=clock_timestamp()-interval '1 second' WHERE token_hash=$1", usecase.TokenDigest(a.Token))
	if _, err := f.auth.Actor(f.ctx, true, a.Token); !errors.Is(err, domain.Unauthorized) {
		t.Fatal("expired token worked", err)
	}
	b := login()
	var group sync.WaitGroup
	results := make(chan error, 2)
	group.Go(func() {
		_, err := f.auth.Login(f.ctx, usecase.LoginInput{Reporter: true, Username: "akademik", Password: "integration-reporter-only"})
		results <- err
	})
	group.Go(func() {
		_, err := f.reporters.Update(f.ctx, usecase.ReporterInput{Actor: f.admin, ID: f.reporter.ID, Change: usecase.ReporterChange{Active: ptr(false)}})
		results <- err
	})
	group.Wait()
	close(results)
	for err := range results {
		if err != nil && !errors.Is(err, domain.Unauthorized) {
			t.Fatal(err)
		}
	}
	if f.count("SELECT count(*) FROM reporter_sessions WHERE reporter_id=$1", f.reporter.ID) != 0 {
		t.Fatal("login race left surviving sessions")
	}
	if _, err := f.auth.Actor(f.ctx, true, b.Token); !errors.Is(err, domain.Unauthorized) {
		t.Fatal("deactivation did not revoke", err)
	}
	if _, err := f.reporters.Update(f.ctx, usecase.ReporterInput{Actor: f.admin, ID: f.reporter.ID, Change: usecase.ReporterChange{Active: ptr(true)}}); err != nil {
		t.Fatal(err)
	}
	c := login()
	if err := f.auth.Logout(f.ctx, c.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := f.auth.Actor(f.ctx, true, c.Token); !errors.Is(err, domain.Unauthorized) {
		t.Fatal("logout did not revoke", err)
	}
}
func TestPostgresOutboxClaimRecoveryAndDeliveryOrder(t *testing.T) {
	f := newFixture(t)
	f.receive(f.message("begin", f.reporter.Phone, "text", "/report", time.Now().UTC().Truncate(time.Second)))
	var group sync.WaitGroup
	claims := make(chan domain.Dispatch, 2)
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		group.Go(func() { job, err := f.store.ClaimDispatch(f.ctx); claims <- job; errs <- err })
	}
	group.Wait()
	close(errs)
	close(claims)
	found := 0
	var job domain.Dispatch
	for claim := range claims {
		if claim.ID != "" {
			job = claim
			found++
		}
	}
	for err := range errs {
		if err != nil && !errors.Is(err, domain.Missing) {
			t.Fatal(err)
		}
	}
	if found != 1 {
		t.Fatal("outbox was claimed more than once")
	}
	f.exec("UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1", job.ID)
	if err := f.store.RecoverDispatches(f.ctx); err != nil {
		t.Fatal(err)
	}
	providerID := "synthetic-provider-1"
	now := time.Now().Truncate(time.Second)
	if err := f.reporting.Delivery(f.ctx, domain.Receipt{ID: providerID, Status: "read", At: now}); err != nil {
		t.Fatal(err)
	}
	outbox := usecase.NewOutbox(f.store, sendFunc(func(context.Context, string, string) (string, error) { return providerID, nil }))
	if worked, err := outbox.DispatchOne(f.ctx); !worked || err != nil {
		t.Fatal(worked, err)
	}
	if err := f.reporting.Delivery(f.ctx, domain.Receipt{ID: providerID, Status: "delivered", At: now.Add(time.Second)}); err != nil {
		t.Fatal(err)
	}
	if f.count("SELECT count(*) FROM outgoing_messages WHERE state='accepted' AND delivery_status='read'") != 1 ||
		f.count("SELECT count(*) FROM pending_whatsapp_deliveries") != 0 ||
		f.count("SELECT count(*) FROM tickets") != 0 {
		t.Fatal("receipt did not attach or incorrectly changed intake")
	}
}
