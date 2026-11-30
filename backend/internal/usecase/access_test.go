package usecase

import (
	"context"
	"errors"
	"testing"

	"tuntashq/internal/domain"
)

func TestUseCasesRejectCrossRoleAccess(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000001"
	ctx := context.Background()
	reporter := domain.Actor{ID: id, Role: domain.ReporterRole}
	administrator := domain.Actor{ID: id, Role: domain.AdminRole}
	if _, err := NewReporters(nil).Read(ctx, reporter, id); !errors.Is(err, domain.Forbidden) {
		t.Fatalf("reporter entered admin reporter use case: %v", err)
	}
	if _, err := NewTickets(nil).Action(ctx, ActionInput{Actor: reporter, TicketID: id, Details: "attempt"}, Resolve); !errors.Is(err, domain.Forbidden) {
		t.Fatalf("reporter entered resolve use case: %v", err)
	}
	if _, err := NewTickets(nil).PortalDetail(ctx, administrator, id); !errors.Is(err, domain.Forbidden) {
		t.Fatalf("admin entered reporter use case: %v", err)
	}
	if _, err := NewTickets(nil).AdminDetail(ctx, domain.Actor{ID: id}, id); !errors.Is(err, domain.Unauthorized) {
		t.Fatalf("actor without a role entered admin use case: %v", err)
	}
}
