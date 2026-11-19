package outbox

import (
	"context"
	"errors"
	"log/slog"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// The dispatcher owns these interfaces. Providers and conversation services implement them.
type Sender interface {
	Send(context.Context, string, string) (string, error)
}
type RelevanceChecker interface {
	Applicable(context.Context, Message) (bool, error)
}
type SendFailure struct{ Category, Reason string }

func (e *SendFailure) Error() string { return e.Reason }

type Service struct {
	repo    Repository
	sender  Sender
	checker RelevanceChecker
	logger  *slog.Logger
}

func New(pool *pgxpool.Pool, sender Sender, checker RelevanceChecker, logger *slog.Logger) *Service {
	return &Service{Repository{pool}, sender, checker, logger}
}
func (s *Service) DispatchOne(ctx context.Context) (bool, error) {
	job, err := s.repo.Claim(ctx)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	applicable, err := s.checker.Applicable(ctx, job)
	if err != nil {
		return true, err
	}
	if !applicable {
		reason := "no_longer_applicable"
		return true, s.repo.Finish(ctx, job, "cancelled", &reason, nil)
	}
	sending, err := s.repo.BeginDispatch(ctx, job)
	if err != nil || !sending {
		return true, err
	}
	// The short authorization transaction has committed. No database lock spans provider I/O.
	providerID, err := s.sender.Send(ctx, job.BoundPhone, job.Body)
	if err != nil {
		failure := &SendFailure{"ambiguous", "unexpected_transport_failure"}
		var known *SendFailure
		if errors.As(err, &known) {
			failure = known
		}
		state := "failed"
		if failure.Category == "transient" && job.Attempts < 5 {
			state = "pending"
		} else if failure.Category == "ambiguous" {
			state = "ambiguous"
		}
		s.logger.Warn("outgoing_failed", "outgoingId", job.ID, "state", state, "reason", failure.Reason, "attempt", job.Attempts)
		return true, s.repo.Finish(ctx, job, state, &failure.Reason, nil)
	}
	// If this write fails, recovery quarantines the sending claim; it cannot become an automatic resend.
	err = s.repo.Finish(ctx, job, "accepted", nil, &providerID)
	if err == nil {
		s.logger.Info("outgoing_accepted", "outgoingId", job.ID, "providerMessageId", providerID, "purpose", job.Purpose)
	}
	return true, err
}
func (s *Service) Recover(ctx context.Context) error {
	count, err := s.repo.Recover(ctx)
	if count > 0 {
		s.logger.Warn("ambiguous_outgoing_claims_recovered", "count", count)
	}
	return err
}
func (s *Service) Delivery(ctx context.Context, update Delivery) error {
	return s.repo.Delivery(ctx, update)
}
