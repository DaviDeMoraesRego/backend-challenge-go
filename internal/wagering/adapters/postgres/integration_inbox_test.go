//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// -----------------------------------------------------------------------------
// Inbox e Outbox
// -----------------------------------------------------------------------------

func TestInbox_RegisterAndRedelivery(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Inbox().Register(txCtx, "worker-1", "msg-1", "hash-original")
	}); err != nil {
		t.Fatalf("Register: %v", err)
	}

	// Reentrega da MESMA mensagem: ErrAlreadyExists (o caso de uso compara hash).
	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Inbox().Register(txCtx, "worker-1", "msg-1", "hash-original")
	})
	if !errors.Is(err, ports.ErrAlreadyExists) {
		t.Fatalf("error = %v, want ErrAlreadyExists", err)
	}

	// Outro CONSUMIDOR pode registrar o mesmo messageId: a PK é composta.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Inbox().Register(txCtx, "worker-2", "msg-1", "hash-original")
	}); err != nil {
		t.Errorf("outro consumidor deveria poder registrar: %v", err)
	}

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		record, err := scope.Inbox().Find(txCtx, "worker-1", "msg-1")
		if err != nil {
			return err
		}
		if record.MessageHash != "hash-original" {
			t.Errorf("MessageHash = %q", record.MessageHash)
		}
		// Ainda não concluída.
		if !record.ProcessedAt.IsZero() {
			t.Errorf("ProcessedAt = %v, want zero antes de MarkProcessed", record.ProcessedAt)
		}
		if err := scope.Inbox().MarkProcessed(txCtx, "worker-1", "msg-1"); err != nil {
			return err
		}
		updated, err := scope.Inbox().Find(txCtx, "worker-1", "msg-1")
		if err != nil {
			return err
		}
		if updated.ProcessedAt.IsZero() {
			t.Errorf("ProcessedAt = zero apos MarkProcessed")
		}
		return nil
	}); err != nil {
		t.Fatalf("Find/MarkProcessed: %v", err)
	}
}
