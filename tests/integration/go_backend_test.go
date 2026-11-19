//go:build integration

package integration

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"tuntashq/internal/auth"
	"tuntashq/internal/conversations"
	"tuntashq/internal/database"
	"tuntashq/internal/fault"
	"tuntashq/internal/outbox"
	"tuntashq/internal/reporters"
	"tuntashq/internal/tickets"
	"tuntashq/internal/validate"
)

func structQuery() tickets.Query { return tickets.Query{Page: validate.Page{Page: 1, Limit: 100}} }
func isStatus(err error, status int) bool {
	var app *fault.Error
	return errors.As(err, &app) && app.Status == status
}

func TestAdminExistingSessionsAndOneTimeSetup(t *testing.T) {
	f := newFixture(t)
	if _, err := auth.Setup(f.ctx, f.pool, "another", "Synthetic-other-password"); !isStatus(err, 409) {
		t.Fatal("setup must not reset admin")
	}
	login, err := f.application.Auth.Login(f.ctx, "admin", "Synthetic-test-password")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.application.Auth.Authenticate(f.ctx, "Bearer "+login.Token); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "admin_sessions", "WHERE token_hash=$1", auth.TokenDigest(login.Token)) != 1 {
		t.Fatal("hash not persisted")
	}
	f.exec(t, "UPDATE admin_sessions SET expires_at=clock_timestamp()-interval '1 second'")
	if _, err = f.application.Auth.Authenticate(f.ctx, "Bearer "+login.Token); !isStatus(err, 401) {
		t.Fatal("expired session accepted")
	}
}
func TestUnknownInactiveAndDuplicateEventsStaySilent(t *testing.T) {
	f := newFixture(t)
	unknown := f.message("text", "/report")
	f.receive(t, unknown)
	reporter := f.reporter(t, syntheticPhone)
	if _, err := f.application.Reporters.Update(f.ctx, reporter.ID, reporters.Change{Active: boolean(false)}); err != nil {
		t.Fatal(err)
	}
	f.receive(t, f.message("text", "/report"))
	if _, err := f.application.Reporters.Update(f.ctx, reporter.ID, reporters.Change{Active: boolean(true)}); err != nil {
		t.Fatal(err)
	}
	f.receive(t, unknown)
	if f.count(t, "reporting_sessions", "") != 0 || f.count(t, "outgoing_messages", "") != 0 {
		t.Fatal("unauthorized/replayed event created work")
	}
}
func TestConcurrentDuplicateSubmission(t *testing.T) {
	f := newFixture(t)
	reporter := f.reporter(t, syntheticPhone)
	start := f.message("text", "/report")
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); failures <- f.application.Conversations.Receive(f.ctx, start) }()
	}
	wg.Wait()
	for range 2 {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	f.receive(t, f.message("text", "Printer rusak"))
	location := f.message("text", "Gedung A")
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); failures <- f.application.Conversations.Receive(f.ctx, location) }()
	}
	wg.Wait()
	for range 2 {
		if err := <-failures; err != nil {
			t.Fatal(err)
		}
	}
	if f.count(t, "tickets", "") != 1 || f.count(t, "outgoing_messages", "WHERE purpose='acknowledgment'") != 1 || f.latest(t, reporter.ID).State != "submitted" {
		t.Fatal("non-atomic duplicate submission")
	}
}
func TestCommandsCaptionsUnsupportedAndOlderEvents(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	f.receive(t, f.message("text", " /RePoRt "))
	old := f.latest(t, r.ID)
	for _, input := range []struct{ kind, text string }{{"unsupported", ""}, {"text", "/report extra"}, {"text", "/back"}, {"text", " "}, {"reaction", ""}} {
		f.time.Add(2000)
		before := f.latest(t, r.ID)
		f.receive(t, f.message(input.kind, input.text))
		after := f.latest(t, r.ID)
		if after.State != "waiting_problem" || !after.ExpiresAt.After(before.ExpiresAt) {
			t.Fatal("invalid activity advanced state or failed to refresh")
		}
	}
	older := f.message("text", "late answer")
	older.ProviderAt = old.LastUserMessageAt
	f.receive(t, older)
	if f.latest(t, r.ID).State != "waiting_problem" {
		t.Fatal("older answer accepted")
	}
	f.receive(t, f.message("caption", "/cancel"))
	if *f.latest(t, r.ID).Problem != "/cancel" {
		t.Fatal("caption executed command")
	}
	f.receive(t, f.message("text", "/report"))
	if f.latest(t, r.ID).State != "waiting_location" {
		t.Fatal("repeat command discarded answers")
	}
}
func TestTimeoutTieConcurrentExpiryAndRestart(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	f.receive(t, f.message("text", "/report"))
	original := f.latest(t, r.ID)
	f.time.Store(original.ExpiresAt.Add(-time.Millisecond).UnixMilli())
	f.receive(t, f.message("unsupported", ""))
	expired, err := f.application.Conversations.Expire(f.ctx, conversations.Candidate{ID: original.ID, ReporterID: r.ID, Revision: original.Revision})
	if err != nil || expired {
		t.Fatal("stale revision expired refreshed session")
	}
	current := f.latest(t, r.ID)
	f.time.Store(current.ExpiresAt.UnixMilli())
	var wg sync.WaitGroup
	wg.Add(2)
	errs := make(chan error, 2)
	go func() {
		defer wg.Done()
		_, err := f.application.Conversations.Expire(f.ctx, conversations.Candidate{ID: current.ID, ReporterID: r.ID, Revision: current.Revision})
		errs <- err
	}()
	go func() {
		defer wg.Done()
		errs <- f.application.Conversations.Receive(f.ctx, f.message("text", "too late"))
	}()
	wg.Wait()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if f.latest(t, r.ID).State != "expired" || f.count(t, "tickets", "") != 0 || f.count(t, "outgoing_messages", "WHERE purpose='expiration'") != 1 {
		t.Fatal("boundary arbitration violated")
	}
	f.receive(t, f.message("text", "/report"))
	fresh := f.latest(t, r.ID)
	if fresh.ID == original.ID || fresh.Problem != nil {
		t.Fatal("replacement reused expired answers")
	}
	f.exec(t, "UPDATE reporting_sessions SET last_user_message_at=statement_timestamp()-interval '11 minutes',expires_at=statement_timestamp()-interval '1 minute' WHERE id=$1", fresh.ID)
	f.time.Store(time.Now().Add(time.Second).UnixMilli())
	if count, err := f.application.Conversations.ExpireDue(f.ctx); err != nil || count != 1 {
		t.Fatal("durable restart expiry failed")
	}
}
func TestAdmissionClockAfterLock(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	f.receive(t, f.message("text", "/report"))
	session := f.latest(t, r.ID)
	blocker, err := f.pool.Begin(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer blocker.Rollback(f.ctx)
	if _, err = blocker.Exec(f.ctx, "SELECT id FROM reporters WHERE id=$1 FOR UPDATE", r.ID); err != nil {
		t.Fatal(err)
	}
	f.time.Store(session.ExpiresAt.Add(-time.Millisecond).UnixMilli())
	done := make(chan error, 1)
	message := f.message("text", "answer")
	go func() { done <- f.application.Conversations.Receive(f.ctx, message) }()
	f.time.Store(session.ExpiresAt.UnixMilli())
	if err = blocker.Commit(f.ctx); err != nil {
		t.Fatal(err)
	}
	if err = <-done; err != nil {
		t.Fatal(err)
	}
	if f.latest(t, r.ID).State != "expired" {
		t.Fatal("clock was checked before arbitration lock")
	}
}
func TestCancelNumberChangesIsolationAndRetainedHistory(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	other := f.reporter(t, "+6281234567891")
	if r.ID == other.ID {
		t.Fatal("department merged identities")
	}
	ticketID := f.report(t)
	if _, err := f.application.Tickets.AddAction(f.ctx, ticketID, "Work", f.adminID); err != nil {
		t.Fatal(err)
	}
	f.receive(t, f.message("text", "/report"))
	old := f.latest(t, r.ID)
	f.receive(t, f.message("text", "/cancel"))
	f.receive(t, f.message("text", "/report"))
	if f.latest(t, r.ID).ID == old.ID {
		t.Fatal("cancel did not start empty draft")
	}
	if _, err := f.application.Reporters.Update(f.ctx, r.ID, reporters.Change{Phone: text("+6281234567892"), DepartmentName: text("Renamed")}); err != nil {
		t.Fatal(err)
	}
	if f.latest(t, r.ID).State != "cancelled" {
		t.Fatal("number change left active draft")
	}
	if err := f.application.Reporters.Delete(f.ctx, r.ID); err != nil {
		t.Fatal(err)
	}
	ticket, err := f.application.Tickets.Get(f.ctx, ticketID)
	if err != nil || ticket.ReporterID != nil || ticket.DepartmentName != "Akademik" || len(ticket.Actions) != 1 {
		t.Fatal("historical identity/actions lost")
	}
}
func TestSubmissionFailureRollsBackEventTicketAndOutbox(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	f.receive(t, f.message("text", "/report"))
	f.receive(t, f.message("text", "Problem"))
	f.exec(t, `CREATE FUNCTION reject_ack() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN IF NEW.purpose='acknowledgment' THEN RAISE EXCEPTION 'synthetic failure'; END IF;RETURN NEW;END $$;CREATE TRIGGER reject_ack BEFORE INSERT ON outgoing_messages FOR EACH ROW EXECUTE FUNCTION reject_ack()`)
	location := f.message("text", "Room")
	if err := f.application.Conversations.Receive(f.ctx, location); err == nil {
		t.Fatal("fault injection did not fail")
	}
	if f.count(t, "tickets", "") != 0 || f.count(t, "incoming_events", "WHERE provider_message_id=$1", location.ID) != 0 || f.latest(t, r.ID).State != "waiting_location" {
		t.Fatal("partial submission committed")
	}
	f.exec(t, "DROP TRIGGER reject_ack ON outgoing_messages")
	f.receive(t, location)
	if f.count(t, "tickets", "") != 1 {
		t.Fatal("retry could not submit")
	}
}
func TestActionLifecycleConcurrencyAndFinalProtection(t *testing.T) {
	for _, progress := range []bool{false, true} {
		t.Run(map[bool]string{false: "direct", true: "progress"}[progress], func(t *testing.T) {
			f := newFixture(t)
			f.reporter(t, syntheticPhone)
			id := f.report(t)
			if progress {
				a, err := f.application.Tickets.AddAction(f.ctx, id, "Work", f.adminID)
				if err != nil {
					t.Fatal(err)
				}
				if err = f.application.Tickets.DeleteAction(f.ctx, id, a.ID); err != nil {
					t.Fatal(err)
				}
				ticket, err := f.application.Tickets.Get(f.ctx, id)
				if err != nil || ticket.Status != "in_progress" {
					t.Fatal("ordinary deletion reversed status")
				}
			}
			var wg sync.WaitGroup
			errs := make(chan error, 2)
			for range 2 {
				wg.Add(1)
				go func() {
					defer wg.Done()
					_, err := f.application.Tickets.Resolve(f.ctx, id, "Fixed and checked", f.adminID)
					errs <- err
				}()
			}
			wg.Wait()
			success := 0
			for range 2 {
				err := <-errs
				if err == nil {
					success++
				} else if !isStatus(err, 409) {
					t.Fatal(err)
				}
			}
			if success != 1 {
				t.Fatal("concurrent resolution not serialized")
			}
			ticket, err := f.application.Tickets.Get(f.ctx, id)
			if err != nil || len(ticket.Actions) != 1 || ticket.Status != "resolved" {
				t.Fatal("invalid final state")
			}
			final := ticket.Actions[0]
			if err = f.application.Tickets.DeleteAction(f.ctx, id, final.ID); !isStatus(err, 409) {
				t.Fatal("final action deletable")
			}
			if _, err = f.application.Tickets.AddAction(f.ctx, id, "new", f.adminID); !isStatus(err, 409) {
				t.Fatal("new resolved action accepted")
			}
			if _, err = f.application.Tickets.EditAction(f.ctx, id, final.ID, "Correction, checked again", f.adminID); err != nil {
				t.Fatal(err)
			}
			if _, err = f.pool.Exec(f.ctx, "UPDATE ticket_actions SET kind='ordinary' WHERE id=$1", final.ID); err == nil {
				t.Fatal("final identity changed")
			}
		})
	}
}
func TestActionAndStatusRollback(t *testing.T) {
	f := newFixture(t)
	f.reporter(t, syntheticPhone)
	id := f.report(t)
	if _, err := f.application.Tickets.Resolve(f.ctx, id, " ", f.adminID); err == nil {
		t.Fatal("blank resolution accepted")
	}
	f.exec(t, `CREATE FUNCTION reject_status() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'synthetic failure';END $$;CREATE TRIGGER reject_status BEFORE UPDATE ON tickets FOR EACH ROW EXECUTE FUNCTION reject_status()`)
	if _, err := f.application.Tickets.AddAction(f.ctx, id, "work", f.adminID); err == nil {
		t.Fatal("expected rollback")
	}
	if _, err := f.application.Tickets.Resolve(f.ctx, id, "fixed", f.adminID); err == nil {
		t.Fatal("expected rollback")
	}
	f.exec(t, "DROP TRIGGER reject_status ON tickets")
	ticket, err := f.application.Tickets.Get(f.ctx, id)
	if err != nil || ticket.Status != "open" || len(ticket.Actions) != 0 {
		t.Fatal("partial action committed")
	}
	if err = database.Transaction(f.ctx, f.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		_, err := tx.Exec(f.ctx, "UPDATE tickets SET status='resolved',resolved_at=clock_timestamp() WHERE id=$1", id)
		return err
	}); err == nil {
		t.Fatal("constraint accepted missing final")
	}
}
func TestOutboxClaimsRetriesRecoveryAndAcknowledgmentRetention(t *testing.T) {
	f := newFixture(t)
	r := f.reporter(t, syntheticPhone)
	f.receive(t, f.message("text", "/report"))
	before := f.latest(t, r.ID)
	f.sender.failure = &outbox.SendFailure{Category: "transient", Reason: "synthetic_429"}
	if _, err := f.application.Outbox.DispatchOne(f.ctx); err != nil {
		t.Fatal(err)
	}
	if !f.latest(t, r.ID).ExpiresAt.Equal(before.ExpiresAt) {
		t.Fatal("send failure changed timer")
	}
	repo := outbox.Repository{DB: f.pool}
	f.exec(t, "UPDATE outgoing_messages SET available_at=clock_timestamp()-interval '1 second'")
	claim, err := repo.Claim(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	f.exec(t, "UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1", claim.ID)
	if err = f.application.Outbox.Recover(f.ctx); err != nil {
		t.Fatal(err)
	}
	replacement, err := repo.Claim(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if begin, err := repo.BeginDispatch(f.ctx, claim); err != nil || begin {
		t.Fatal("stale claim began send")
	}
	if begin, err := repo.BeginDispatch(f.ctx, replacement); err != nil || !begin {
		t.Fatal("new claim could not send")
	}
	f.exec(t, "UPDATE outgoing_messages SET claimed_at=clock_timestamp()-interval '2 minutes' WHERE id=$1", claim.ID)
	if err = f.application.Outbox.Recover(f.ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "outgoing_messages", "WHERE state='ambiguous'") != 1 {
		t.Fatal("unknown network outcome retried")
	}
	id := f.report(t)
	if _, err = f.application.Outbox.DispatchOne(f.ctx); err != nil {
		t.Fatal(err)
	}
	ticket, err := f.application.Tickets.Get(f.ctx, id)
	if err != nil || ticket.Status != "open" {
		t.Fatal("ack failure lost committed ticket")
	}
}
