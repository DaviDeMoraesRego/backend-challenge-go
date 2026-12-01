//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// -----------------------------------------------------------------------------
// WagerTransaction
// -----------------------------------------------------------------------------

func TestTransaction_RoundTripWithNullableFields(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	created := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")
	openingID := mustTransactionID(t, "0192f298-345e-7e38-af88-e43f851a819d")

	opening, err := transaction.NewOpening(transaction.NewOpeningParams{
		ID:       openingID,
		PlayerID: created.PlayerID(),
		WalletID: created.ID(),
		Amount:   mustMoney(t, "1000.00"),
		Now:      testNow,
	})
	if err != nil {
		t.Fatalf("NewOpening: %v", err)
	}

	// Grava carteira + OPENING (todos os metadados externos são NULL aqui).
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if err := scope.Wallets().Insert(txCtx, created); err != nil {
			return err
		}
		return scope.Transactions().Insert(txCtx, opening)
	}); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	// Relê e confere que os campos NULÁVEIS voltaram corretamente vazios.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		loaded, err := scope.Transactions().FindByID(txCtx, openingID)
		if err != nil {
			return err
		}
		if loaded.State() != transaction.StateProcessed {
			t.Errorf("State = %q, want %q", loaded.State(), transaction.StateProcessed)
		}
		if loaded.ProviderID() != "" {
			t.Errorf("ProviderID = %q, want vazio (OPENING e interno)", loaded.ProviderID())
		}
		if loaded.IdempotencyKey() != "" {
			t.Errorf("IdempotencyKey = %q, want vazio", loaded.IdempotencyKey())
		}
		if result := loaded.ResultBalance(); !result.Valid || result.Value.String() != "1000.00" {
			t.Errorf("ResultBalance = %+v, want 1000.00", result)
		}
		if loaded.ProcessedAt().IsZero() {
			t.Errorf("ProcessedAt = zero, want preenchido")
		}
		return nil
	}); err != nil {
		t.Fatalf("relitura: %v", err)
	}

	// E a busca por (provider, externalId) de uma operação interna não a encontra,
	// comprovando o filtro `origin = 'EXTERNAL'`.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		_, err := scope.Transactions().FindByProviderAndExternalID(txCtx, "provider-a", "qualquer")
		if !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("error = %v, want ErrNotFound", err)
		}
		return nil
	}); err != nil {
		t.Fatalf("busca externa: %v", err)
	}
}

func TestTransaction_UniqueConstraints(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	created := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Wallets().Insert(txCtx, created)
	}); err != nil {
		t.Fatalf("Insert carteira: %v", err)
	}

	newExternal := func(t *testing.T, id, externalID, idempotencyKey string) *transaction.Transaction {
		t.Helper()
		hash, err := transaction.NewPayloadHash("aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa")
		if err != nil {
			t.Fatalf("NewPayloadHash: %v", err)
		}
		tx, err := transaction.NewExternal(transaction.NewExternalParams{
			ID:                    mustTransactionID(t, id),
			Kind:                  transaction.KindBet,
			PlayerID:              created.PlayerID(),
			WalletID:              created.ID(),
			Amount:                mustMoney(t, "25.00"),
			ProviderID:            "provider-a",
			ExternalTransactionID: transaction.ExternalTransactionID(externalID),
			IdempotencyKey:        transaction.IdempotencyKey(idempotencyKey),
			PayloadHash:           hash,
			RoundID:               "round-987",
			GameID:                "fortune-chimp",
			CorrelationID:         "corr-1",
			Now:                   testNow,
		})
		if err != nil {
			t.Fatalf("NewExternal: %v", err)
		}
		if err := tx.MarkProcessed(mustMoney(t, "75.00"), testNow); err != nil {
			t.Fatalf("MarkProcessed: %v", err)
		}
		return tx
	}

	first := newExternal(t, "0192f298-0000-7000-8000-000000000001", "tx-1", "provider-a:tx-1")
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Transactions().Insert(txCtx, first)
	}); err != nil {
		t.Fatalf("primeiro Insert: %v", err)
	}

	t.Run("chave_de_idempotencia_repetida", func(t *testing.T) {
		// Mesma chave, identidade e externalId diferentes.
		duplicate := newExternal(t, "0192f298-0000-7000-8000-000000000002", "tx-2", "provider-a:tx-1")
		err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
			return scope.Transactions().Insert(txCtx, duplicate)
		})
		if !errors.Is(err, ports.ErrAlreadyExists) {
			t.Errorf("error = %v, want ErrAlreadyExists", err)
		}
	})

	t.Run("par_externo_repetido", func(t *testing.T) {
		// Mesmo (providerId, externalId), com OUTRA chave (§9).
		duplicate := newExternal(t, "0192f298-0000-7000-8000-000000000003", "tx-1", "provider-a:outra-chave")
		err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
			return scope.Transactions().Insert(txCtx, duplicate)
		})
		if !errors.Is(err, ports.ErrAlreadyExists) {
			t.Errorf("error = %v, want ErrAlreadyExists", err)
		}
	})
}
