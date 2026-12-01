//go:build integration

// Bateria de concorrência do §13 contra o sistema real (HTTP -> use case -> Postgres),
// com requisições disparadas em paralelo. Rodar com:
//
//	go test -tags=integration -race ./internal/wagering/adapters/httpapi/ -v
//
// Requer o Postgres do docker compose (ou TEST_DATABASE_URL). O que está sob teste é a
// coordenação entre requisições simultâneas (locks de linha, constraints únicas,
// releitura pós-lock) — impossível de provar com fakes. A autenticação é falsa de
// propósito; a real é exercitada pelo teste de fumaça.
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/clock"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/idgen"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/metrics"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/httpapi"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/usecases"
)

const defaultTestDatabaseURL = "postgres://wager:wager@localhost:5432/wager?sslmode=disable"

// fakeVerifier mapeia tokens literais para identidades. Ver a nota no cabeçalho.
type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, token string) (ports.Principal, error) {
	switch token {
	case "internal":
		return ports.Principal{Scope: ports.ScopeInternal}, nil
	case "provider-a":
		return ports.Principal{Scope: ports.ScopeProvider, ProviderID: "provider-a"}, nil
	default:
		return ports.Principal{}, errors.New("invalid token")
	}
}

func newTestServer(t *testing.T) *httptest.Server {
	t.Helper()

	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		url = defaultTestDatabaseURL
	}

	ctx := context.Background()
	pool, err := database.NewPool(ctx, database.PoolConfig{URL: url, MaxConns: 25})
	if err != nil {
		t.Fatalf("nao foi possivel conectar em %s: %v (suba o ambiente com docker compose up -d)", url, err)
	}
	t.Cleanup(pool.Close)

	resetDatabase(t, pool)

	uow := postgres.NewUnitOfWork(pool)
	clk := clock.New()
	ids := idgen.New()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))

	handlers := httpapi.NewHandlers(
		usecases.NewOpenWalletService(uow, clk, ids),
		usecases.NewPlaceWagerOperationService(uow, clk, ids, usecases.PlaceWagerOperationConfig{
			PendingReferenceBaseBackoff: time.Second,
		}),
		usecases.NewGetWalletService(uow),
		usecases.NewGetWalletLedgerService(uow),
		usecases.NewGetWagerTransactionService(uow),
		usecases.NewGetWagerTransactionByExternalIDService(uow),
		usecases.NewReconcileWalletService(uow),
		logger,
		metrics.New(),
	)

	router := httpapi.NewRouter(httpapi.RouterDeps{
		Handlers:    handlers,
		Verifier:    fakeVerifier{},
		IDGenerator: ids,
		Logger:      logger,
		Metrics:     metrics.New(),
	})

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	return server
}

// resetDatabase desabilita os triggers de imutabilidade e trunca todas as tabelas num
// único comando (sem CASCADE, que propagaria ao ledger protegido).
func resetDatabase(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	ctx := context.Background()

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

type apiClient struct {
	server *httptest.Server
}

func (c apiClient) do(t *testing.T, method, path, token, body, idempotencyKey string) (int, map[string]any) {
	t.Helper()

	var reader io.Reader
	if body != "" {
		reader = bytes.NewBufferString(body)
	}

	request, err := http.NewRequest(method, c.server.URL+path, reader)
	if err != nil {
		t.Fatalf("nao foi possivel montar a requisicao: %v", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Content-Type", "application/json")
	if idempotencyKey != "" {
		request.Header.Set("Idempotency-Key", idempotencyKey)
	}

	response, err := c.server.Client().Do(request)
	if err != nil {
		t.Fatalf("requisicao falhou: %v", err)
	}
	defer response.Body.Close()

	raw, _ := io.ReadAll(response.Body)
	decoded := map[string]any{}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &decoded)
	}
	return response.StatusCode, decoded
}

// openWallet abre uma carteira pelo endpoint interno.
func (c apiClient) openWallet(t *testing.T, playerID, amount string) string {
	t.Helper()

	body := fmt.Sprintf(`{"playerId":%q,"initialBalance":{"amount":%q,"currency":"BRL"}}`, playerID, amount)
	status, response := c.do(t, http.MethodPost, "/wallets", "internal", body, "")
	if status != http.StatusCreated {
		t.Fatalf("abertura de carteira devolveu %d: %v", status, response)
	}
	return response["id"].(string)
}

// betBody monta o corpo de uma operação.
func betBody(playerID, walletID, externalID, amount string) string {
	return fmt.Sprintf(`{
		"providerId":"provider-a",
		"externalTransactionId":%q,
		"playerId":%q,
		"walletId":%q,
		"roundId":"round-987",
		"gameId":"fortune-chimp",
		"kind":"BET",
		"money":{"amount":%q,"currency":"BRL"}
	}`, externalID, playerID, walletID, amount)
}

// TestConcurrentDuplicateBets (§13.1): a mesma operação (mesma chave) 50 vezes em
// paralelo; apenas uma movimenta o saldo e as demais viram replay. Prova a idempotência
// persistente sob corrida (as perdedoras perdem o índice único e releem o vencedor).
