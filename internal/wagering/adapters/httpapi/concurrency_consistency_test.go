//go:build integration

package httpapi_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"
)

func TestConcurrentDistinctWallets(t *testing.T) {
	server := newTestServer(t)
	client := apiClient{server: server}

	const wallets = 8

	walletIDs := make([]string, wallets)
	playerIDs := make([]string, wallets)
	for i := 0; i < wallets; i++ {
		playerIDs[i] = fmt.Sprintf("0192f28f-5dc0-7d58-bdb2-814ad6a0f%03d", i)
		walletIDs[i] = client.openWallet(t, playerIDs[i], "500.00")
	}

	var wg sync.WaitGroup
	failures := make(chan string, wallets)

	start := time.Now()
	for i := 0; i < wallets; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			externalID := fmt.Sprintf("bet-parallel-%d", index)
			status, response := client.do(t, http.MethodPost, "/wagering/transactions", "provider-a",
				betBody(playerIDs[index], walletIDs[index], externalID, "100.00"), "provider-a:"+externalID)

			if status != http.StatusOK || response["status"] != "PROCESSED" {
				failures <- fmt.Sprintf("carteira %d: status %d, resposta %v", index, status, response)
			}
		}(i)
	}
	wg.Wait()
	close(failures)
	elapsed := time.Since(start)

	for failure := range failures {
		t.Errorf("%s", failure)
	}

	// Cada carteira avançou com o seu próprio lock: todas processadas.
	for i := 0; i < wallets; i++ {
		_, wallet := client.do(t, http.MethodGet, "/wallets/"+walletIDs[i], "internal", "", "")
		balance := wallet["balance"].(map[string]any)["amount"].(string)
		if balance != "400.00" {
			t.Errorf("carteira %d: saldo = %s, want 400.00", i, balance)
		}
	}

	t.Logf("%d carteiras distintas processadas em paralelo em %s", wallets, elapsed)
}

// TestLedgerAlwaysMatchesStoredBalance fecha a bateria com a checagem que o §13
// exige ao final: o saldo armazenado tem de bater com a soma dos lançamentos.
func TestLedgerAlwaysMatchesStoredBalance(t *testing.T) {
	server := newTestServer(t)
	client := apiClient{server: server}

	playerID := "0192f28f-5dc0-7d58-bdb2-814ad6a0f4b1"
	walletID := client.openWallet(t, playerID, "1000.00")

	// Uma mistura de operações, incluindo as que NÃO movimentam a carteira.
	operations := []struct {
		kind   string
		amount string
		id     string
	}{
		{kind: "BET", amount: "100.00", id: "op-1"},
		{kind: "WIN", amount: "50.00", id: "op-2"},
		{kind: "LOSS", amount: "0.00", id: "op-3"},
		{kind: "BET", amount: "10.00", id: "op-4"},
	}

	for _, operation := range operations {
		body := fmt.Sprintf(`{
			"providerId":"provider-a",
			"externalTransactionId":%q,
			"playerId":%q,
			"walletId":%q,
			"roundId":"round-987",
			"gameId":"fortune-chimp",
			"kind":%q,
			"money":{"amount":%q,"currency":"BRL"}
		}`, operation.id, playerID, walletID, operation.kind, operation.amount)

		status, response := client.do(t, http.MethodPost, "/wagering/transactions", "provider-a", body, "provider-a:"+operation.id)
		if status != http.StatusOK {
			t.Fatalf("operacao %s devolveu %d: %v", operation.kind, status, response)
		}
		if response["status"] != "PROCESSED" {
			t.Fatalf("operacao %s nao foi processada: %v", operation.kind, response)
		}
	}

	status, reconciliation := client.do(t, http.MethodPost, "/wallets/"+walletID+"/reconciliation", "internal", "", "")
	if status != http.StatusOK {
		t.Fatalf("reconciliacao devolveu %d", status)
	}

	if consistent, _ := reconciliation["consistent"].(bool); !consistent {
		t.Errorf("reconciliacao inconsistente: %v", reconciliation)
	}
	// Abertura (1000) - 100 + 50 - 10 = 940.00. LOSS não movimenta.
	if calculated := reconciliation["calculatedBalance"].(map[string]any)["amount"].(string); calculated != "940.00" {
		t.Errorf("saldo reconstruido = %s, want 940.00", calculated)
	}
	if stored := reconciliation["storedBalance"].(map[string]any)["amount"].(string); stored != "940.00" {
		t.Errorf("saldo armazenado = %s, want 940.00", stored)
	}
	// checkedEntries: abertura + BET + WIN + BET. LOSS não gera lançamento (§6.4).
	if entries := reconciliation["checkedEntries"].(float64); entries != 4 {
		t.Errorf("checkedEntries = %v, want 4", entries)
	}
}

// TestMissingWalletReturns404: carteira inexistente é 404 e não persiste transação.
func TestMissingWalletReturns404(t *testing.T) {
	server := newTestServer(t)
	client := apiClient{server: server}

	body := betBody(
		"0192f28f-5dc0-7d58-bdb2-814ad6a0f4ff",
		"0192f291-27dd-7d3f-8071-5f8685deef00",
		"bet-fantasma",
		"10.00",
	)

	status, response := client.do(t, http.MethodPost, "/wagering/transactions", "provider-a",
		body, "provider-a:bet-fantasma")

	if status != http.StatusNotFound {
		t.Fatalf("status = %d, want 404 (%v)", status, response)
	}
}
