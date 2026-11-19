package worker

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"tuntashq/internal/config"
)

type slowWork struct {
	polls  atomic.Int32
	sent   atomic.Int32
	second chan struct{}
	once   sync.Once
}

func (w *slowWork) ExpireDue(context.Context) (int, error) {
	if w.polls.Add(1) >= 2 {
		w.once.Do(func() { close(w.second) })
	}
	return 0, nil
}
func (w *slowWork) Recover(context.Context) error { return nil }
func (w *slowWork) DispatchOne(ctx context.Context) (bool, error) {
	w.sent.Add(1)
	<-ctx.Done()
	return true, ctx.Err()
}
func TestExpiryIsIndependentAndCancellationDrains(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	work := &slowWork{second: make(chan struct{})}
	done := make(chan struct{})
	go func() { Run(ctx, work, work, config.Logger("silent")); close(done) }()
	select {
	case <-work.second:
	case <-time.After(3 * time.Second):
		t.Fatal("slow outgoing call blocked expiration polling")
	}
	if work.sent.Load() != 1 {
		t.Fatal("unexpected concurrent dispatch")
	}
	cancel()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("worker goroutines did not stop")
	}
}
