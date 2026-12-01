//go:build integration

// Integração do adapter Postgres contra um Postgres real (build tag `integration`):
// constraints, locks, atomicidade, imutabilidade do ledger e reserva do outbox.
//
//	go test -tags=integration ./internal/wagering/adapters/postgres/ -v
//
// Usa o Postgres do docker compose (ou TEST_DATABASE_URL). CUIDADO: resetDatabase
// trunca as tabelas do domínio.
package postgres_test

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

const defaultTestDatabaseURL = "postgres://wager:wager@localhost:5432/wager?sslmode=disable"

// pool é compartilhado pela suíte: o isolamento vem do reset, não de um pool por teste.
var pool *pgxpool.Pool

func TestMain(m *testing.M) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = defaultTestDatabaseURL
	}

	ctx := context.Background()
	created, err := database.NewPool(ctx, database.PoolConfig{URL: url, MaxConns: 10})
	if err != nil {
		fmt.Fprintf(os.Stderr, "integracao: nao foi possivel conectar em %s: %v\n", url, err)
		fmt.Fprintf(os.Stderr, "dica: suba o ambiente com `docker compose up -d`\n")
		os.Exit(1)
	}
	pool = created

	code := m.Run()
	pool.Close()
	os.Exit(code)
}

// resetDatabase limpa o estado antes de cada teste.
func resetDatabase(t *testing.T) {
	t.Helper()
	ctx := context.Background()

	// Os triggers de imutabilidade precisam ser desabilitados para o TRUNCATE do ledger
	// (§5.5). Todas as tabelas vão num único TRUNCATE sem CASCADE (o CASCADE propagaria
	// ao ledger protegido). Statements separados porque o pgx não aceita múltiplos
	// comandos no protocolo estendido.
	statements := []string{
		`ALTER TABLE wallet_ledger_entries DISABLE TRIGGER USER`,
		`TRUNCATE wallet_ledger_entries, outbox_events, inbox_messages, wager_transactions, wallets RESTART IDENTITY`,
		`ALTER TABLE wallet_ledger_entries ENABLE TRIGGER USER`,
	}
	for _, statement := range statements {
		if _, err := pool.Exec(ctx, statement); err != nil {
			t.Fatalf("reset falhou em %q: %v", statement, err)
		}
	}
}

var testNow = time.Date(2026, time.September, 8, 12, 0, 0, 0, time.UTC)

func mustMoney(t *testing.T, amount string) money.Money {
	t.Helper()
	m, err := money.Parse(amount, money.BRL)
	if err != nil {
		t.Fatalf("money.Parse(%q): %v", amount, err)
	}
	return m
}

func mustWallet(t *testing.T, id string, balance string) *wallet.Wallet {
	t.Helper()

	walletID, err := wallet.NewID(id)
	if err != nil {
		t.Fatalf("wallet.NewID: %v", err)
	}
	playerID, err := wallet.NewPlayerID("0192f28f-5dc0-7d58-bdb2-814ad6a0f4a1")
	if err != nil {
		t.Fatalf("wallet.NewPlayerID: %v", err)
	}
	w, err := wallet.New(walletID, playerID, mustMoney(t, balance), testNow)
	if err != nil {
		t.Fatalf("wallet.New: %v", err)
	}
	return w
}

func mustTransactionID(t *testing.T, id string) transaction.ID {
	t.Helper()
	txID, err := transaction.NewID(id)
	if err != nil {
		t.Fatalf("transaction.NewID: %v", err)
	}
	return txID
}

// validHash monta um PayloadHash de 64 hexadecimais sem depender de `strings`.
func validHash(t *testing.T, seed byte) transaction.PayloadHash {
	t.Helper()
	raw := make([]byte, 64)
	for i := range raw {
		raw[i] = seed
	}
	hash, err := transaction.NewPayloadHash(string(raw))
	if err != nil {
		t.Fatalf("NewPayloadHash: %v", err)
	}
	return hash
}

// newProcessedBet monta uma BET externa já PROCESSED. A transação precisa existir porque
// wallet_ledger_entries.transaction_id é FK para wager_transactions.id (§6.4).
func newProcessedBet(t *testing.T, w *wallet.Wallet, txID transaction.ID, amount string, resultBalance string) *transaction.Transaction {
	t.Helper()

	bet, err := transaction.NewExternal(transaction.NewExternalParams{
		ID:                    txID,
		Kind:                  transaction.KindBet,
		PlayerID:              w.PlayerID(),
		WalletID:              w.ID(),
		Amount:                mustMoney(t, amount),
		ProviderID:            "provider-a",
		ExternalTransactionID: transaction.ExternalTransactionID(txID.String()),
		IdempotencyKey:        transaction.IdempotencyKey("provider-a:" + txID.String()),
		PayloadHash:           validHash(t, 'b'),
		RoundID:               "round-987",
		GameID:                "fortune-chimp",
		CorrelationID:         "corr-1",
		Now:                   testNow,
	})
	if err != nil {
		t.Fatalf("NewExternal: %v", err)
	}
	if err := bet.MarkProcessed(mustMoney(t, resultBalance), testNow); err != nil {
		t.Fatalf("MarkProcessed: %v", err)
	}
	return bet
}
