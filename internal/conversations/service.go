package conversations

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"tuntashq/internal/database"
	"tuntashq/internal/outbox"
	"tuntashq/internal/reporters"
	"tuntashq/internal/tickets"
	"tuntashq/internal/validate"
)

const Inactivity = 10 * time.Minute

type Service struct {
	pool   *pgxpool.Pool
	logger *slog.Logger
	clock  database.Clock
}

func New(pool *pgxpool.Pool, logger *slog.Logger, clock database.Clock) *Service {
	if clock == nil {
		clock = database.WallClock
	}
	return &Service{pool, logger, clock}
}
func target(reporter reporters.Reporter) outbox.Target {
	return outbox.Target{ReporterID: reporter.ID, Phone: reporter.Phone, BindingID: reporter.BindingID}
}
func guard(session *Session, ticketID *string) outbox.Guard {
	return outbox.Guard{SessionID: &session.ID, TicketID: ticketID, State: &session.State, Revision: &session.Revision}
}
func RevokeReporter(ctx context.Context, tx pgx.Tx, id, reason string) error {
	if err := (Repository{tx}).CancelReporter(ctx, id, reason); err != nil {
		return err
	}
	return (outbox.Repository{DB: tx}).CancelReporter(ctx, id)
}

func (s *Service) Receive(ctx context.Context, message Incoming) error {
	outcome := ""
	var reporterID, sessionID *string
	err := database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		repo := Repository{tx}
		out := outbox.Repository{DB: tx}
		fresh, err := repo.RecordEvent(ctx, message)
		if err != nil {
			return err
		}
		if !fresh {
			outcome = "duplicate"
			return nil
		}
		reporter, err := (reporters.Repository{DB: tx}).ByPhoneLocked(ctx, message.Phone)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		now, err := s.clock(ctx, tx)
		if err != nil {
			return err
		}
		if reporter.ID == "" || !reporter.Active {
			outcome = "unauthorized"
			return repo.FinishEvent(ctx, message.ID, nil, nil, now, outcome)
		}
		reporterID = &reporter.ID
		session, err := repo.Latest(ctx, reporter.ID)
		if err != nil {
			return err
		}
		finish := func(result string) error {
			outcome = result
			if session != nil {
				sessionID = &session.ID
			}
			return repo.FinishEvent(ctx, message.ID, reporterID, sessionID, now, outcome)
		}
		latest, err := repo.LatestProviderTime(ctx, reporter.ID)
		if err != nil {
			return err
		}
		if message.ProviderAt.Before(reporter.PhoneBoundAt.Truncate(time.Second)) || (latest != nil && message.ProviderAt.Before(*latest)) {
			return finish("older_event")
		}
		if session != nil && session.Active() && !session.ExpiresAt.After(now) {
			if err = s.terminalize(ctx, repo, out, session, reporter, "expired", "inactivity"); err != nil {
				return err
			}
		}
		text := ""
		if message.Content.Kind == "text" || message.Content.Kind == "caption" {
			text = validate.Trim(message.Content.Text)
		}
		command := ""
		hasCommand := message.Content.Kind == "text" && strings.HasPrefix(text, "/")
		if hasCommand {
			command = strings.ToLower(text)
		}
		if session == nil || !session.Active() {
			if command == "/report" && message.ProviderAt.Add(Inactivity).After(now) {
				if session != nil {
					if err = out.CancelDraft(ctx, session.ID); err != nil {
						return err
					}
				}
				session, err = repo.Start(ctx, reporter, message.ProviderAt)
				if err != nil {
					return err
				}
				if err = out.Enqueue(ctx, target(reporter), "prompt", question(session), message.ID, guard(session, nil)); err != nil {
					return err
				}
				return finish("started")
			}
			if message.Content.Kind != "reaction" {
				reply := Guidance
				if command == "/cancel" {
					reply = "Tidak ada laporan aktif untuk dibatalkan."
				} else if command == "/report" || (!hasCommand && session != nil && (session.State == "expired" || session.State == "failed")) {
					reply = Restart
				}
				if err = out.Enqueue(ctx, target(reporter), "guidance", reply, message.ID, outbox.Guard{}); err != nil {
					return err
				}
			}
			return finish("idle")
		}
		if command == "/cancel" {
			if err = s.terminalize(ctx, repo, out, session, reporter, "cancelled", "user_cancelled"); err != nil {
				return err
			}
			if err = out.Enqueue(ctx, target(reporter), "cancel", "Laporan dibatalkan.", message.ID, guard(session, nil)); err != nil {
				return err
			}
			return finish("cancelled")
		}
		if message.ProviderAt.After(session.LastUserMessageAt) {
			session.LastUserMessageAt = message.ProviderAt
		}
		session.ExpiresAt = session.LastUserMessageAt.Add(Inactivity)
		session.Revision++
		reply := ""
		purpose := "guidance"
		switch {
		case command == "/report":
			reply = question(session)
			purpose = "prompt"
		case hasCommand:
			reply = Guidance
		case message.Content.Kind == "reaction": // Refresh user activity without a reaction reply loop.
		case text == "" || strings.ContainsRune(text, 0) || utf8.RuneCountInString(text) > 2000:
			reply = TextRequired
		case session.State == "waiting_problem":
			session.Problem = &text
			session.State = "waiting_location"
			reply = question(session)
			purpose = "prompt"
		default:
			if session.Problem == nil {
				if err = s.terminalize(ctx, repo, out, session, reporter, "failed", "missing_problem"); err != nil {
					return err
				}
				return finish("failed")
			}
			session.Location = &text
			ticket, err := (tickets.Repository{DB: tx}).Submit(ctx, session.ID, reporter.ID, reporter.DepartmentName, *session.Problem, text)
			if err != nil {
				return err
			}
			session.State = "submitted"
			reason := "ticket_created"
			session.TerminalReason = &reason
			if err = repo.Save(ctx, session); err != nil {
				return err
			}
			if err = out.CancelDraft(ctx, session.ID); err != nil {
				return err
			}
			body := fmt.Sprintf("Laporan %s berhasil dicatat.\nKendala: %s\nLokasi: %s", ticket.Reference, ticket.Problem, ticket.Location)
			if err = out.Enqueue(ctx, target(reporter), "acknowledgment", body, message.ID, guard(session, &ticket.ID)); err != nil {
				return err
			}
			return finish("submitted")
		}
		if err = repo.Save(ctx, session); err != nil {
			return err
		}
		if reply != "" {
			if err = out.Enqueue(ctx, target(reporter), purpose, reply, message.ID, guard(session, nil)); err != nil {
				return err
			}
		}
		return finish("active")
	})
	if err == nil {
		s.logger.Info("incoming_processed", "providerMessageId", message.ID, "providerAt", message.ProviderAt, "receivedAt", message.ReceivedAt, "contentType", message.Content.Kind, "reporterId", reporterID, "sessionId", sessionID, "outcome", outcome)
	}
	return err
}
func (s *Service) terminalize(ctx context.Context, repo Repository, out outbox.Repository, session *Session, reporter reporters.Reporter, state, reason string) error {
	session.State = state
	session.TerminalReason = &reason
	session.Revision++
	if err := repo.Save(ctx, session); err != nil {
		return err
	}
	if err := out.CancelDraft(ctx, session.ID); err != nil {
		return err
	}
	if state != "cancelled" {
		return out.Enqueue(ctx, target(reporter), "expiration", ExpirationNotice, "terminal:"+session.ID, guard(session, nil))
	}
	return nil
}
func (s *Service) Expire(ctx context.Context, candidate Candidate) (bool, error) {
	expired := false
	err := database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		reporter, err := (reporters.Repository{DB: tx}).Find(ctx, candidate.ReporterID, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !reporter.Active {
			return nil
		}
		repo := Repository{tx}
		session, err := repo.Find(ctx, candidate.ID)
		if err != nil {
			return err
		}
		now, err := s.clock(ctx, tx)
		if err != nil {
			return err
		}
		if session == nil || session.ReporterID == nil || *session.ReporterID != reporter.ID || !session.Active() || session.Revision != candidate.Revision || session.ExpiresAt.After(now) || session.BindingID != reporter.BindingID {
			return nil
		}
		if err = s.terminalize(ctx, repo, outbox.Repository{DB: tx}, session, reporter, "expired", "inactivity"); err != nil {
			return err
		}
		expired = true
		return nil
	})
	return expired, err
}
func (s *Service) ExpireDue(ctx context.Context) (int, error) {
	candidates, err := (Repository{s.pool}).Due(ctx)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, candidate := range candidates {
		expired, err := s.Expire(ctx, candidate)
		if err != nil {
			return count, err
		}
		if expired {
			count++
		}
	}
	return count, nil
}
func (s *Service) FailDraft(ctx context.Context, reporterID, sessionID string, revision int, reason string) error {
	return database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		reporter, err := (reporters.Repository{DB: tx}).Find(ctx, reporterID, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !reporter.Active {
			return nil
		}
		repo := Repository{tx}
		session, err := repo.Find(ctx, sessionID)
		if err != nil {
			return err
		}
		if session == nil || session.ReporterID == nil || *session.ReporterID != reporter.ID || !session.Active() || session.Revision != revision || session.BindingID != reporter.BindingID {
			return nil
		}
		s.logger.Error("draft_processing_failed", "reporterId", reporterID, "sessionId", sessionID, "reason", reason)
		return s.terminalize(ctx, repo, outbox.Repository{DB: tx}, session, reporter, "failed", reason)
	})
}

// Applicability belongs to conversation rules; the dispatcher owns transport/claims only.
func (s *Service) Applicable(ctx context.Context, job outbox.Message) (bool, error) {
	if job.ReporterID == nil {
		return false, nil
	}
	applicable := false
	err := database.Transaction(ctx, s.pool, pgx.TxOptions{}, func(tx pgx.Tx) error {
		reporter, err := (reporters.Repository{DB: tx}).Find(ctx, *job.ReporterID, true)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if !reporter.Active || reporter.Phone != job.BoundPhone || reporter.BindingID != job.BindingID {
			return nil
		}
		repo := Repository{tx}
		latest, err := repo.Latest(ctx, reporter.ID)
		if err != nil {
			return err
		}
		now, err := s.clock(ctx, tx)
		if err != nil {
			return err
		}
		lastInbound, err := repo.LatestProviderTime(ctx, reporter.ID)
		if err != nil {
			return err
		}
		if lastInbound == nil || now.Sub(*lastInbound) >= 24*time.Hour {
			return nil
		}
		if job.Purpose == "acknowledgment" {
			if job.SessionID == nil {
				return nil
			}
			session, err := repo.Find(ctx, *job.SessionID)
			if err != nil {
				return err
			}
			applicable = session != nil && session.State == "submitted" && job.TicketID != nil
			return nil
		}
		if job.SessionID == nil {
			applicable = latest == nil || !latest.Active()
			return nil
		}
		if latest == nil || latest.ID != *job.SessionID {
			return nil
		}
		switch job.Purpose {
		case "expiration":
			applicable = latest.State == "expired" || latest.State == "failed"
		case "cancel":
			applicable = latest.State == "cancelled" && latest.TerminalReason != nil && *latest.TerminalReason == "user_cancelled"
		default:
			applicable = latest.Active() && latest.ExpiresAt.After(now) && job.ExpectedState != nil && latest.State == *job.ExpectedState && (job.Purpose == "prompt" || (job.ExpectedRevision != nil && latest.Revision == *job.ExpectedRevision))
		}
		return nil
	})
	return applicable, err
}
