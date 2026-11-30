package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"tuntashq/internal/domain"
)

type memoryConversation struct {
	draft      domain.Draft
	now        time.Time
	jobs       []domain.Notice
	suppressed bool
	tickets    int
	fail       error
}

func (c *memoryConversation) Draft() domain.Draft { return c.draft }
func (c *memoryConversation) Clock() time.Time    { return c.now }
func (c *memoryConversation) Save(_ context.Context, d domain.Draft) (domain.Draft, error) {
	if d.ID == "" {
		d.ID = "new"
	}
	c.draft = d
	return d, nil
}
func (c *memoryConversation) Submit(_ context.Context, d domain.Draft) (domain.Ticket, error) {
	if c.fail != nil {
		return domain.Ticket{}, c.fail
	}
	c.draft = d
	c.tickets++
	return domain.Ticket{ID: "saved", Reference: "THQ-0001", Problem: d.Problem, Location: d.Location}, nil
}
func (c *memoryConversation) Queue(_ context.Context, n domain.Notice) error {
	c.jobs = append(c.jobs, n)
	return nil
}
func (c *memoryConversation) Suppress(_ context.Context, _ string) error {
	c.suppressed = true
	return nil
}
func TestDeadlineAdmissionAndFreshRestart(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	before := &memoryConversation{now: start.Add(Inactivity - time.Nanosecond), draft: domain.Draft{ID: "draft", State: domain.Problem, LastMessage: start, ExpiresAt: start.Add(Inactivity), Revision: 1}}
	base := before.draft
	outcome, err := processMessage(ctx, before, domain.Message{ID: "answer", Kind: "image", Text: " /report ", SentAt: start.Add(time.Minute)})
	if err != nil || outcome != "problem_saved" || before.draft.Problem != "/report" || before.draft.Revision != 2 || !before.draft.ExpiresAt.Equal(start.Add(11*time.Minute)) {
		t.Fatalf("admitted before deadline: %s %+v %v", outcome, before.draft, err)
	}
	exact := &memoryConversation{now: base.ExpiresAt, draft: base}
	outcome, err = processMessage(ctx, exact, domain.Message{ID: "late", Kind: "text", Text: "late", SentAt: start.Add(time.Minute)})
	if err != nil || outcome != "expired" || exact.draft.State != domain.Expired || !exact.suppressed || len(exact.jobs) != 1 || exact.jobs[0].Body != expirationNotice {
		t.Fatalf("expiry: %s %+v %v", outcome, exact, err)
	}
	outcome, err = processMessage(ctx, exact, domain.Message{ID: "next", Kind: "text", Text: " /REPORT ", SentAt: exact.now})
	if err != nil || outcome != "started" || exact.draft.ID == "draft" || exact.draft.Problem != "" {
		t.Fatalf("restart: %s %+v %v", outcome, exact.draft, err)
	}
}
func TestMessageStateTransitions(t *testing.T) {
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	c := &memoryConversation{now: now}
	send := func(id, kind, body string, at time.Time, want string) {
		t.Helper()
		outcome, err := processMessage(ctx, c, domain.Message{ID: id, Kind: kind, Text: body, SentAt: at})
		if err != nil || outcome != want {
			t.Fatalf("%s: got %q %v, want %q", id, outcome, err, want)
		}
	}
	send("stale", "text", "/report", now.Add(-Inactivity), "restart_required")
	send("combined", "text", "/report printer", now, "idle")
	send("start", "text", "/report", now, "started")
	send("oversized", "text", strings.Repeat("✓", 2001), now.Add(time.Second), "unsupported")
	send("blank", "text", "  ", now.Add(2*time.Second), "unsupported")
	send("audio", "audio", "ignored", now.Add(3*time.Second), "unsupported")
	send("older", "text", "stale answer", now.Add(time.Second), "older")
	if c.draft.State != domain.Problem || c.draft.Revision != 4 {
		t.Fatalf("unexpected draft %+v", c.draft)
	}
	send("answer", "image", strings.Repeat("a", 2000), now.Add(3*time.Second), "problem_saved")
	send("repeat", "text", "/report", now.Add(4*time.Second), "repeated")
	last := len(c.jobs)
	send("reaction", "reaction", "", now.Add(5*time.Second), "reaction")
	if len(c.jobs) != last {
		t.Fatal("reaction produced a reply")
	}
	send("cancel", "text", "/cancel", now.Add(6*time.Second), "cancelled")
	if !c.suppressed || c.tickets != 0 {
		t.Fatal("cancellation left pending work or submitted a ticket")
	}
	send("new", "text", "/report", now.Add(7*time.Second), "started")
	send("problem", "text", strings.Repeat("a", 2000), now.Add(8*time.Second), "problem_saved")
	c.fail = errors.New("injected persistence failure")
	if _, err := processMessage(ctx, c, domain.Message{ID: "loc", Kind: "text", Text: "room", SentAt: now.Add(9 * time.Second)}); !errors.Is(err, c.fail) {
		t.Fatal(err)
	}
	c.fail = nil
	send("loc", "text", strings.Repeat("b", 2000), now.Add(9*time.Second), "submitted")
	a, b := c.jobs[len(c.jobs)-2], c.jobs[len(c.jobs)-1]
	if c.tickets != 1 || a.Part != 0 || b.Part != 1 || a.Group != b.Group || len([]rune(a.Body+b.Body)) < 4000 || a.TicketID != "saved" {
		t.Fatalf("acknowledgment parts: %s %s", a.Key, b.Key)
	}
}
func TestStaleDispatchGuard(t *testing.T) {
	now := time.Now()
	state := DispatchState{Active: true, Phone: "+6281234567890", Binding: "old", LatestSession: "first", DraftState: domain.Problem, ExpiresAt: now.Add(time.Minute), Now: now}
	job := domain.Dispatch{Phone: state.Phone, Binding: state.Binding, SessionID: state.LatestSession, Purpose: "prompt", State: domain.Problem}
	if !applicable(job, state) {
		t.Fatal("current prompt must be sendable")
	}
	state.DraftState = domain.Location
	if applicable(job, state) {
		t.Fatal("stale question must be suppressed")
	}
	job.Purpose = "expiration"
	state.DraftState = domain.Expired
	if !applicable(job, state) {
		t.Fatal("current expiration notice must be sendable")
	}
	state.LatestSession = "replacement"
	if applicable(job, state) {
		t.Fatal("superseded expiration notice must be suppressed")
	}
	state.Binding = "new"
	job.Purpose = "acknowledgment"
	state.DraftState = domain.Submitted
	if applicable(job, state) {
		t.Fatal("notice must not be sent after a rebind")
	}
}
