//go:build integration

package integration

import (
	"encoding/json"
	"os"
	"os/exec"
	"testing"
	"time"

	"tuntashq/internal/conversations"
)

func TestNodeToGoPendingWorkAndDedupCutover(t *testing.T) {
	f := newFixture(t)
	command := exec.CommandContext(f.ctx, "node", "--import", "tsx", "tests/fixtures/queue-cutover.mjs")
	command.Dir = f.root
	command.Env = append(os.Environ(), "DATABASE_URL="+f.pool.Config().ConnString())
	output, err := command.Output()
	if err != nil {
		t.Fatal("Node fixture failed before cutover; operational diagnostics withheld")
	}
	var old struct {
		ReporterID string    `json:"reporterId"`
		SessionID  string    `json:"sessionId"`
		Revision   int       `json:"revision"`
		ExpiresAt  time.Time `json:"expiresAt"`
		ClaimID    string    `json:"claimId"`
	}
	if err = json.Unmarshal(output, &old); err != nil {
		t.Fatal(err)
	}
	f.time.Store(time.Now().Add(time.Second).UnixMilli())
	if err = f.application.Outbox.Recover(f.ctx); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "outgoing_messages", "WHERE id=$1 AND state='pending'", old.ClaimID) != 1 {
		t.Fatal("unattempted Node claim not recovered")
	}
	session := f.latest(t, old.ReporterID)
	if session.ID != old.SessionID || session.State != "waiting_location" || !session.ExpiresAt.Truncate(time.Millisecond).Equal(old.ExpiresAt) {
		t.Fatal("draft or deadline changed across runtime")
	}
	duplicate := f.message("text", "/report")
	duplicate.ID = "wamid.node-cutover-0"
	f.receive(t, duplicate)
	if f.latest(t, old.ReporterID).Revision != old.Revision {
		t.Fatal("old duplicate reset draft")
	}
	f.receive(t, f.message("text", "Go-supplied location"))
	ticketID := f.reportTicketForSession(t, old.SessionID)
	ticket, err := f.application.Tickets.Get(f.ctx, ticketID)
	if err != nil || ticket.Problem != "Node-saved problem" || ticket.Location != "Go-supplied location" {
		t.Fatal("cutover lost original accepted answers")
	}
	oldCandidate := conversations.Candidate{ID: old.SessionID, ReporterID: old.ReporterID, Revision: old.Revision}
	if changed, err := f.application.Conversations.Expire(f.ctx, oldCandidate); err != nil || changed {
		t.Fatal("old timer revived/expired a submitted Node draft")
	}
	for range 10 {
		worked, err := f.application.Outbox.DispatchOne(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		if !worked {
			break
		}
	}
	if f.count(t, "tickets", "WHERE session_id=$1", old.SessionID) != 1 {
		t.Fatal("duplicate ticket across runtime cutover")
	}
	_, token, err := f.application.Portal.Login(f.ctx, "cutover.node", syntheticPassword)
	if err != nil {
		t.Fatal("Node-provisioned password not accepted after cutover")
	}
	if _, err = f.application.Portal.Authenticate(f.ctx, token); err != nil {
		t.Fatal(err)
	}
}
func (f *fixture) reportTicketForSession(t *testing.T, sessionID string) string {
	t.Helper()
	var id string
	if err := f.pool.QueryRow(f.ctx, "SELECT id FROM tickets WHERE session_id=$1", sessionID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}
