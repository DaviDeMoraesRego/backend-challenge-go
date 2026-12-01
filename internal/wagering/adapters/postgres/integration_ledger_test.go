//go:build integration

package postgres_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// -----------------------------------------------------------------------------
// Ledger
// -----------------------------------------------------------------------------

// seedWalletWithLedger cria carteira + lançamento de abertura, devolvendo a wallet.
func seedWalletWithLedger(t *testing.T, uow ports.UnitOfWork, id string, amount string) *wallet.Wallet {
	t.Helper()
	ctx := context.Background()

	w := mustWallet(t, id, amount)
	openingID := mustTransactionID(t, "0192f291-0000-7000-8000-000000000001")

	movement, err := wallet.NewOpeningMovement(w.Balance())
	if err != nil {
		t.Fatalf("NewOpeningMovement: %v", err)
	}
	opening, err := transaction.NewOpening(transaction.NewOpeningParams{
		ID:       openingID,
		PlayerID: w.PlayerID(),
		WalletID: w.ID(),
		Amount:   w.Balance(),
		Now:      testNow,
	})
	if err != nil {
		t.Fatalf("NewOpening: %v", err)
	}
	entry, err := ledger.NewEntryFromMovement(w.ID(), openingID, movement, testNow)
	if err != nil {
		t.Fatalf("NewEntryFromMovement: %v", err)
	}

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if err := scope.Wallets().Insert(txCtx, w); err != nil {
			return err
		}
		if err := scope.Transactions().Insert(txCtx, opening); err != nil {
			return err
		}
		return scope.Ledger().Append(txCtx, entry)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}
	return w
}

func TestLedger_AppendAndCursorPagination(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := seedWalletWithLedger(t, uow, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")

	// Dois débitos, cada um com sua transação (UNIQUE por (wallet, transaction)).
	for i := 1; i <= 2; i++ {
		index := i
		if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
			locked, err := scope.Wallets().LockByID(txCtx, w.ID())
			if err != nil {
				return err
			}
			movement, err := locked.Debit(mustMoney(t, "25.00"), testNow)
			if err != nil {
				return err
			}
			txID := mustTransactionID(t, fmt.Sprintf("0192f291-0000-7000-8000-00000000000%d", index+1))
			// A transação precisa existir ANTES do lançamento (FK do §6.4).
			bet := newProcessedBet(t, w, txID, "25.00", movement.BalanceAfter().String())

			entry, err := ledger.NewEntryFromMovement(w.ID(), txID, movement, testNow)
			if err != nil {
				return err
			}
			if err := scope.Wallets().Update(txCtx, locked); err != nil {
				return err
			}
			if err := scope.Transactions().Insert(txCtx, bet); err != nil {
				return err
			}
			return scope.Ledger().Append(txCtx, entry)
		}); err != nil {
			t.Fatalf("debito %d: %v", i, err)
		}
	}

	// Página de 2: deve devolver os dois PRIMEIROS (abertura + primeiro débito).
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		page, err := scope.Ledger().ListByWallet(txCtx, w.ID(), 0, 2)
		if err != nil {
			return err
		}
		if len(page) != 2 {
			t.Fatalf("primeira pagina = %d, want 2", len(page))
		}
		if page[0].Direction() != wallet.Credit {
			t.Errorf("primeiro lancamento = %q, want %q", page[0].Direction(), wallet.Credit)
		}

		// Página seguinte a partir do cursor (id do último entregue).
		page2, err := scope.Ledger().ListByWallet(txCtx, w.ID(), page[1].ID(), 2)
		if err != nil {
			return err
		}
		if len(page2) != 1 {
			t.Fatalf("segunda pagina = %d, want 1", len(page2))
		}
		// Cursor por id NÃO repete nem pula lançamentos.
		if page2[0].ID() <= page[1].ID() {
			t.Errorf("segunda pagina sobrepos a primeira: %d <= %d", page2[0].ID(), page[1].ID())
		}
		// O saldo posterior encadeia com o anterior (§6.4).
		if !page2[0].BalanceBefore().Equal(page[1].BalanceAfter()) {
			t.Errorf("cadeia de saldo quebrada entre %s e %s",
				page[1].BalanceAfter(), page2[0].BalanceBefore())
		}
		return nil
	}); err != nil {
		t.Fatalf("paginacao: %v", err)
	}
}

// TestLedger_AppendOnly prova no BANCO REAL a garantia do §5.5. Foi este teste
// que revelou que o trigger também bloqueia o TRUNCATE usado na limpeza.
func TestLedger_AppendOnly(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := seedWalletWithLedger(t, uow, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")

	t.Run("update_recusado", func(t *testing.T) {
		_, err := pool.Exec(ctx, `UPDATE wallet_ledger_entries SET amount_minor = 1 WHERE wallet_id = $1::uuid`, w.ID().String())
		if err == nil {
			t.Fatalf("UPDATE foi aceito — o ledger NAO seria append-only")
		}
	})

	t.Run("delete_recusado", func(t *testing.T) {
		_, err := pool.Exec(ctx, `DELETE FROM wallet_ledger_entries WHERE wallet_id = $1::uuid`, w.ID().String())
		if err == nil {
			t.Fatalf("DELETE foi aceito — o ledger NAO seria append-only")
		}
	})

	t.Run("truncate_recusado", func(t *testing.T) {
		_, err := pool.Exec(ctx, `TRUNCATE wallet_ledger_entries`)
		if err == nil {
			t.Fatalf("TRUNCATE foi aceito — o ledger NAO seria append-only")
		}
	})
}

func TestLedger_UniquePerTransaction(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := seedWalletWithLedger(t, uow, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")
	openingTxID := mustTransactionID(t, "0192f291-0000-7000-8000-000000000001")

	// A MESMA transação não pode lançar duas vezes na mesma carteira (§6.4) —
	// é o backstop contra movimentação duplicada.
	movement, err := wallet.NewOpeningMovement(mustMoney(t, "10.00"))
	if err != nil {
		t.Fatalf("NewOpeningMovement: %v", err)
	}
	duplicate, err := ledger.NewEntry(ledger.NewEntryParams{
		WalletID:      w.ID(),
		TransactionID: openingTxID,
		Direction:     wallet.Credit,
		Amount:        mustMoney(t, "10.00"),
		BalanceBefore: mustMoney(t, "1000.00"),
		BalanceAfter:  mustMoney(t, "1010.00"),
		OccurredAt:    testNow,
	})
	if err != nil {
		t.Fatalf("NewEntry: %v", err)
	}
	_ = movement

	err = uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		return scope.Ledger().Append(txCtx, duplicate)
	})
	if !errors.Is(err, ports.ErrAlreadyExists) {
		t.Errorf("error = %v, want ErrAlreadyExists", err)
	}
}

func TestLedger_SumSignedAmounts(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	w := seedWalletWithLedger(t, uow, "0192f291-27dd-7d3f-8071-5f8685deef37", "1000.00")

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		locked, err := scope.Wallets().LockByID(txCtx, w.ID())
		if err != nil {
			return err
		}
		movement, err := locked.Debit(mustMoney(t, "25.00"), testNow)
		if err != nil {
			return err
		}
		txID := mustTransactionID(t, "0192f291-0000-7000-8000-000000000002")
		bet := newProcessedBet(t, w, txID, "25.00", movement.BalanceAfter().String())

		entry, err := ledger.NewEntryFromMovement(w.ID(), txID, movement, testNow)
		if err != nil {
			return err
		}
		if err := scope.Wallets().Update(txCtx, locked); err != nil {
			return err
		}
		if err := scope.Transactions().Insert(txCtx, bet); err != nil {
			return err
		}
		return scope.Ledger().Append(txCtx, entry)
	}); err != nil {
		t.Fatalf("debito: %v", err)
	}

	// 1000.00 (crédito) - 25.00 (débito) = 975.00 — o mesmo cálculo do §9.
	err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		total, err := scope.Ledger().SumSignedAmounts(txCtx, w.ID())
		if err != nil {
			return err
		}
		if got := total.String(); got != "975.00" {
			t.Errorf("SumSignedAmounts = %q, want %q", got, "975.00")
		}
		count, err := scope.Ledger().CountByWallet(txCtx, w.ID())
		if err != nil {
			return err
		}
		if count != 2 {
			t.Errorf("CountByWallet = %d, want 2", count)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("soma: %v", err)
	}
}

func TestLedger_CurrencyPreserved(t *testing.T) {
	resetDatabase(t)
	ctx := context.Background()
	uow := postgres.NewUnitOfWork(pool)

	playerID, err := wallet.NewPlayerID("0192f28f-5dc0-7d58-bdb2-814ad6a0f4c1")
	if err != nil {
		t.Fatalf("NewPlayerID: %v", err)
	}
	walletID, err := wallet.NewID("0192f291-27dd-7d3f-8071-5f8685deef99")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	balance, err := money.Parse("1000.00", money.USD)
	if err != nil {
		t.Fatalf("money.Parse: %v", err)
	}
	w, err := wallet.New(walletID, playerID, balance, testNow)
	if err != nil {
		t.Fatalf("wallet.New: %v", err)
	}

	openingID := mustTransactionID(t, "0192f291-0000-7000-8000-0000000000a1")
	movement, err := wallet.NewOpeningMovement(balance)
	if err != nil {
		t.Fatalf("NewOpeningMovement: %v", err)
	}
	opening, err := transaction.NewOpening(transaction.NewOpeningParams{
		ID:       openingID,
		PlayerID: playerID,
		WalletID: walletID,
		Amount:   balance,
		Now:      testNow,
	})
	if err != nil {
		t.Fatalf("NewOpening: %v", err)
	}
	entry, err := ledger.NewEntryFromMovement(walletID, openingID, movement, testNow)
	if err != nil {
		t.Fatalf("NewEntryFromMovement: %v", err)
	}

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		if err := scope.Wallets().Insert(txCtx, w); err != nil {
			return err
		}
		if err := scope.Transactions().Insert(txCtx, opening); err != nil {
			return err
		}
		return scope.Ledger().Append(txCtx, entry)
	}); err != nil {
		t.Fatalf("seed: %v", err)
	}

	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		page, err := scope.Ledger().ListByWallet(txCtx, walletID, 0, 10)
		if err != nil {
			return err
		}
		if len(page) != 1 {
			t.Fatalf("lancamentos = %d, want 1", len(page))
		}
		if got := page[0].Amount().Currency(); got != money.USD {
			t.Errorf("moeda do valor = %q, want %q", got, money.USD)
		}
		if got := page[0].BalanceAfter().Currency(); got != money.USD {
			t.Errorf("moeda do saldo posterior = %q, want %q", got, money.USD)
		}
		return nil
	}); err != nil {
		t.Fatalf("ListByWallet: %v", err)
	}

	// A reconciliação também deriva a moeda da carteira.
	if err := uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		total, err := scope.Ledger().SumSignedAmounts(txCtx, walletID)
		if err != nil {
			return err
		}
		if total.Currency() != money.USD || total.String() != "1000.00" {
			t.Errorf("soma = %s %s, want 1000.00 USD", total.String(), total.Currency())
		}
		return nil
	}); err != nil {
		t.Fatalf("SumSignedAmounts: %v", err)
	}
}
