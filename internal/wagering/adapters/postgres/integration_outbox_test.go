//go:build integration

package postgres_test

import (
	"context"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestOutbox_AppendClaimPublishLifecycle(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	eventID := "0192f2a0-0000-7000-8000-000000000001"
	aggregateID := "0192f291-27dd-7d3f-8071-5f8685deef37"

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Outbox().Append(txCtx, ports.OutboxRecord{
			EventID:       eventID,
			AggregateType: "Wallet",
			AggregateID:   aggregateID,
			EventType:     "WalletBalanceChanged",
			EventVersion:  1,
			Payload:       []byte(`{"eventId":"` + eventID + `"}`),
			CorrelationID: "corr-1",
			OccurredAt:    testNow,
			NextAttemptAt: testNow,
		})
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	// Reserva com lease.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		claimed, err := scope.Outbox().ClaimPending(txCtx, testNow, testNow.Add(30*time.Second), 10)
		if err != nil {
			return err
		}
		if len(claimed) != 1 {
			t.Fatalf("claimed = %d, want 1", len(claimed))
		}
		record := claimed[0]
		if record.EventID != eventID {
			t.Errorf("EventID = %q, want %q", record.EventID, eventID)
		}
		if record.AggregateID != aggregateID {
			t.Errorf("AggregateID = %q, want %q", record.AggregateID, aggregateID)
		}
		if record.CorrelationID != "corr-1" {
			t.Errorf("CorrelationID = %q", record.CorrelationID)
		}
		return scope.Outbox().MarkPublished(txCtx, eventID, testNow)
	}); err != nil {
		t.Fatalf("ClaimPending/MarkPublished: %v", err)
	}

	// Segunda rodada: nada pendente.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		claimed, err := scope.Outbox().ClaimPending(txCtx, testNow.Add(time.Minute), testNow.Add(2*time.Minute), 10)
		if err != nil {
			return err
		}
		if len(claimed) != 0 {
			t.Errorf("claimed = %d, want 0 (evento ja publicado)", len(claimed))
		}
		return nil
	}); err != nil {
		t.Fatalf("segunda rodada: %v", err)
	}
}

// TestOutbox_LeasePreventsDoubleClaim prova que o LEASE deixa o evento
// indisponível para uma segunda reserva antes de vencer (§11) — sem manter
// nenhuma transação aberta.
func TestOutbox_LeasePreventsDoubleClaim(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Outbox().Append(txCtx, ports.OutboxRecord{
			EventID:       "0192f2a0-0000-7000-8000-000000000002",
			AggregateType: "Wallet",
			AggregateID:   "0192f291-27dd-7d3f-8071-5f8685deef37",
			EventType:     "WalletBalanceChanged",
			EventVersion:  1,
			Payload:       []byte(`{}`),
			OccurredAt:    testNow,
			NextAttemptAt: testNow,
		})
	}); err != nil {
		t.Fatalf("Append: %v", err)
	}

	leaseUntil := testNow.Add(30 * time.Second)

	// Primeira reserva: pega o evento.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		claimed, err := scope.Outbox().ClaimPending(txCtx, testNow, leaseUntil, 10)
		if err != nil {
			return err
		}
		if len(claimed) != 1 {
			t.Fatalf("primeira reserva = %d, want 1", len(claimed))
		}
		return nil
	}); err != nil {
		t.Fatalf("primeira reserva: %v", err)
	}

	// Segunda reserva DENTRO do lease: não pode pegar o mesmo evento.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		claimed, err := scope.Outbox().ClaimPending(txCtx, testNow.Add(time.Second), leaseUntil, 10)
		if err != nil {
			return err
		}
		if len(claimed) != 0 {
			t.Errorf("segunda reserva = %d, want 0 (lease ainda valido)", len(claimed))
		}
		return nil
	}); err != nil {
		t.Fatalf("segunda reserva: %v", err)
	}

	// Terceira reserva APÓS o lease: o trabalho abandonado é recuperado (§11).
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		claimed, err := scope.Outbox().ClaimPending(txCtx, leaseUntil.Add(time.Second), leaseUntil.Add(time.Minute), 10)
		if err != nil {
			return err
		}
		if len(claimed) != 1 {
			t.Errorf("reserva apos o lease = %d, want 1 (trabalho abandonado recuperado)", len(claimed))
		}
		return nil
	}); err != nil {
		t.Fatalf("terceira reserva: %v", err)
	}
}
