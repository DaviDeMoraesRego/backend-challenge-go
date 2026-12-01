//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestWallet_InsertFindAndLock(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	created := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")

	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Wallets().Insert(txCtx, created)
	})
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	// Leitura simples e leitura com LOCK devem devolver o MESMO estado.
	err = uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		found, err := scope.Wallets().FindByID(txCtx, created.ID())
		if err != nil {
			return err
		}
		if found.Balance().String() != "100.00" {
			t.Errorf("FindByID balance = %q, want %q", found.Balance().String(), "100.00")
		}

		locked, err := scope.Wallets().LockByID(txCtx, created.ID())
		if err != nil {
			return err
		}
		if locked.Version() != 1 {
			t.Errorf("LockByID version = %d, want 1", locked.Version())
		}
		return nil
	})
	if err != nil {
		t.Fatalf("leitura com lock: %v", err)
	}
}

func TestWallet_DuplicatePlayerCurrency(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	first := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")
	// MESMO jogador e MESMA moeda, identidade diferente: o UNIQUE (player_id,
	// currency) do schema precisa recusar (§6.2/§9).
	second := mustWallet(t, "0192f291-0000-7000-8000-000000000002", "50.00")

	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if err := scope.Wallets().Insert(txCtx, first); err != nil {
			return err
		}
		return scope.Wallets().Insert(txCtx, second)
	})
	if !errors.Is(err, ports.ErrAlreadyExists) {
		t.Fatalf("error = %v, want ErrAlreadyExists", err)
	}
}

func TestWallet_UpdateRejectsStaleVersion(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	created := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Wallets().Insert(txCtx, created)
	}); err != nil {
		t.Fatalf("Insert: %v", err)
	}

	// Lê, debita e persiste (versão 1 -> 2).
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		w, err := scope.Wallets().LockByID(txCtx, created.ID())
		if err != nil {
			return err
		}
		if _, err := w.Debit(mustMoney(t, "25.00"), testNow); err != nil {
			return err
		}
		return scope.Wallets().Update(txCtx, w)
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	// Agora tentamos gravar um agregado OBSOLETO (versão 1, saldo 100.00).
	// A cláusula `AND version < $3` do UPDATE impede o lost update (§5.7):
	// a linha não é encontrada e a operação vira ErrNotFound.
	stale := mustWallet(t, "0192f291-27dd-7d3f-8071-5f8685deef37", "100.00")

	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Wallets().Update(txCtx, stale)
	})
	if !errors.Is(err, ports.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound (lost update bloqueado)", err)
	}

	// E o saldo real permanece o da escrita válida.
	err = uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		found, err := scope.Wallets().FindByID(txCtx, created.ID())
		if err != nil {
			return err
		}
		if got := found.Balance().String(); got != "75.00" {
			t.Errorf("saldo = %q, want %q (o UPDATE obsoleto NAO pode ter passado)", got, "75.00")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("verificacao: %v", err)
	}
}
