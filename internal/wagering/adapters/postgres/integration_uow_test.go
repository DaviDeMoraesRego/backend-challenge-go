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
// UnitOfWork
// -----------------------------------------------------------------------------

func TestUnitOfWork_RollbackOnError(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")

	sentinel := errors.New("falha de negocio no meio do bloco")
	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if err := scope.Wallets().Insert(txCtx, w); err != nil {
			return err
		}
		return sentinel
	})
	// O erro ORIGINAL precisa chegar ao chamador (não o do rollback).
	if !errors.Is(err, sentinel) {
		t.Fatalf("error = %v, want o sentinel do bloco", err)
	}

	// E nada foi persistido: a carteira não existe.
	err = uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if _, err := scope.Wallets().FindByID(txCtx, w.ID()); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("carteira encontrada apos rollback")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verificacao: %v", err)
	}
}

func TestUnitOfWork_RollbackOnPanic(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")

	func() {
		defer func() {
			// O panic DEVE ser repropagado: engoli-lo esconderia um bug.
			if recover() == nil {
				t.Fatalf("o panic nao foi repropagado")
			}
		}()
		_ = uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
			if err := scope.Wallets().Insert(txCtx, w); err != nil {
				return err
			}
			panic("bug inesperado no meio da transacao")
		})
	}()

	// Rollback aconteceu: a carteira não foi criada.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if _, err := scope.Wallets().FindByID(txCtx, w.ID()); !errors.Is(err, ports.ErrNotFound) {
			t.Errorf("carteira encontrada apos panic (rollback nao aconteceu)")
		}
		return nil
	}); err != nil {
		t.Fatalf("verificacao: %v", err)
	}

	// E o pool continua saudável: a conexão voltou, sem transação pendurada.
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("pool ficou inutilizavel apos o panic: %v", err)
	}
}

// TestLedger_CurrencyPreserved: a leitura do ledger traz a moeda da carteira (via JOIN).
