package usecase

import (
	"context"
	"errors"
	"fmt"
	"time"

	"tuntashq/internal/domain"
)

var RetryDelivery = errors.New("transient provider response")
var AmbiguousDelivery = errors.New("delivery outcome unknown")
var RejectedDelivery = errors.New("provider rejected delivery")

type DispatchState struct {
	Active                        bool
	Phone, Binding, LatestSession string
	DraftState                    domain.State
	ExpiresAt, Now                time.Time
}
type DispatchResult struct {
	ProviderID, State, Reason string
	Delay                     time.Duration
}
type OutboxRepository interface {
	ClaimDispatch(context.Context) (domain.Dispatch, error)
	PrepareDispatch(context.Context, domain.Dispatch, func(DispatchState) bool) (bool, error)
	FinishDispatch(context.Context, domain.Dispatch, DispatchResult) error
	RecoverDispatches(context.Context) error
}
type Messenger interface {
	Send(context.Context, string, string) (string, error)
}
type Outbox struct {
	repo      OutboxRepository
	messenger Messenger
}

func NewOutbox(repo OutboxRepository, messenger Messenger) *Outbox {
	return &Outbox{repo: repo, messenger: messenger}
}
func (s *Outbox) Recover(ctx context.Context) error { return s.repo.RecoverDispatches(ctx) }
func (s *Outbox) DispatchOne(ctx context.Context) (bool, error) {
	job, err := s.repo.ClaimDispatch(ctx)
	if errors.Is(err, domain.Missing) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	ready, err := s.repo.PrepareDispatch(ctx, job, func(state DispatchState) bool { return applicable(job, state) })
	if err != nil || !ready {
		return true, err
	}
	call, cancel := context.WithTimeout(ctx, 8*time.Second)
	id, err := s.messenger.Send(call, job.Phone, job.Body)
	cancel()
	result := DispatchResult{State: "accepted", ProviderID: id}
	switch {
	case errors.Is(err, RetryDelivery) && job.Attempts < 4:
		result = DispatchResult{State: "pending", Reason: "provider_transient", Delay: time.Duration(1<<job.Attempts) * time.Second}
	case errors.Is(err, RetryDelivery), errors.Is(err, RejectedDelivery):
		result = DispatchResult{State: "failed", Reason: "provider_rejected_or_retries_exhausted"}
	case err != nil || id == "":
		result = DispatchResult{State: "ambiguous", Reason: "provider_outcome_unknown"}
	}
	persist, stop := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
	defer stop()
	if err := s.repo.FinishDispatch(persist, job, result); err != nil {
		return true, fmt.Errorf("persist outbox job %s result: %w", job.ID, err)
	}
	if result.State == "ambiguous" || result.State == "failed" {
		return true, fmt.Errorf("outbox job %s attempt %d: %s", job.ID, job.Attempts, result.Reason)
	}
	return true, nil
}
func applicable(job domain.Dispatch, state DispatchState) bool {
	if !state.Active || state.Phone != job.Phone || state.Binding != job.Binding {
		return false
	}
	if job.Purpose == "acknowledgment" {
		return state.DraftState == domain.Submitted
	}
	if state.LatestSession != job.SessionID {
		return false
	}
	switch job.Purpose {
	case "prompt", "guidance":
		if job.State == "" {
			return !state.DraftState.Active()
		}
		return state.DraftState == job.State && state.Now.Before(state.ExpiresAt)
	case "expiration":
		return state.DraftState == domain.Expired || state.DraftState == domain.Failed
	case "cancel":
		return state.DraftState == domain.Cancelled
	}
	return false
}
