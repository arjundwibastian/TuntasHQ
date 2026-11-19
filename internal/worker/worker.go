package worker

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"tuntashq/internal/fault"
)

type Expirer interface {
	ExpireDue(context.Context) (int, error)
}
type Dispatcher interface {
	DispatchOne(context.Context) (bool, error)
	Recover(context.Context) error
}

func wait(ctx context.Context, duration time.Duration) bool {
	timer := time.NewTimer(duration)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
func Run(ctx context.Context, expiry Expirer, dispatch Dispatcher, logger *slog.Logger) {
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for ctx.Err() == nil {
			operation, cancel := context.WithTimeout(ctx, 15*time.Second)
			_, err := expiry.ExpireDue(operation)
			if err == nil {
				err = dispatch.Recover(operation)
			}
			cancel()
			if err != nil && ctx.Err() == nil {
				logger.Error("expiration_poll_failed", "errorCode", fault.Code(err))
			}
			if !wait(ctx, time.Second) {
				return
			}
		}
	}()
	go func() {
		defer wg.Done()
		for ctx.Err() == nil {
			operation, cancel := context.WithTimeout(ctx, 15*time.Second)
			worked, err := dispatch.DispatchOne(operation)
			cancel()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				logger.Error("outgoing_poll_failed", "errorCode", fault.Code(err))
				if !wait(ctx, time.Second) {
					return
				}
			} else if !worked && !wait(ctx, 250*time.Millisecond) {
				return
			}
		}
	}()
	wg.Wait()
}
