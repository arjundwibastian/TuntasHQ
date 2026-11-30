package worker

import (
	"context"
	"log/slog"
	"time"

	"tuntashq/internal/usecase"
)

func ExpireDue(ctx context.Context, reporting *usecase.Reporting) error {
	for {
		n, err := reporting.ExpireBatch(ctx, 50)
		if err != nil || n < 50 {
			return err
		}
	}
}
func Expirations(ctx context.Context, reporting *usecase.Reporting, logger *slog.Logger) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := ExpireDue(ctx, reporting); err != nil && ctx.Err() == nil {
				logger.Error("expiration batch failed", "error", err.Error())
			}
		}
	}
}
func Deliveries(ctx context.Context, outbox *usecase.Outbox, logger *slog.Logger) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	var nextRecovery time.Time
	for {
		if ctx.Err() != nil {
			return
		}
		if now := time.Now(); !now.Before(nextRecovery) {
			if err := outbox.Recover(ctx); err != nil && ctx.Err() == nil {
				logger.Error("outbox recovery failed", "error", err.Error())
			}
			nextRecovery = now.Add(30 * time.Second)
		}
		worked, err := outbox.DispatchOne(ctx)
		if err != nil && ctx.Err() == nil {
			logger.Warn("outbox dispatch issue", "error", err.Error())
		}
		if worked && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
