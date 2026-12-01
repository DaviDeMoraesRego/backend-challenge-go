//go:build integration

package httpapi_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

func TestConcurrentTwoBetsDispute(t *testing.T) {
	server := newTestServer(t)
	client := apiClient{server: server}

	playerID := "0192f28f-5dc0-7d58-bdb2-814ad6a0f4a2"
	walletID := client.openWallet(t, playerID, "100.00")

	type outcome struct {
		status   string
		failure  string
		balance  string
		httpCode int
	}

	results := make([]outcome, 2)
	var wg sync.WaitGroup

	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			externalID := fmt.Sprintf("bet-dispute-%d", index+1)
			httpStatus, response := client.do(t, http.MethodPost, "/wagering/transactions", "provider-a",
				betBody(playerID, walletID, externalID, "80.00"), "provider-a:"+externalID)

			result := outcome{httpCode: httpStatus}
			if state, ok := response["status"].(string); ok {
				result.status = state
			}
			if code, ok := response["failureCode"].(string); ok {
				result.failure = code
			}
			if balance, ok := response["balance"].(map[string]any); ok {
				result.balance = balance["amount"].(string)
			}
			results[index] = result
		}(i)
	}
	wg.Wait()

	var processed, rejected int
	for _, result := range results {
		switch result.status {
		case "PROCESSED":
			processed++
		case "REJECTED":
			rejected++
		}
	}

	if processed != 1 {
		t.Errorf("apostas processadas = %d, want 1 (resultados: %+v)", processed, results)
	}
	if rejected != 1 {
		t.Errorf("apostas rejeitadas = %d, want 1 (resultados: %+v)", rejected, results)
	}

	// A rejeição precisa ser por SALDO, com o código próprio de aposta (§7).
	for _, result := range results {
		if result.status == "REJECTED" && result.failure != "BET_INSUFFICIENT_FUNDS" {
			t.Errorf("failureCode = %q, want BET_INSUFFICIENT_FUNDS", result.failure)
		}
	}

	_, wallet := client.do(t, http.MethodGet, "/wallets/"+walletID, "internal", "", "")
	balance := wallet["balance"].(map[string]any)["amount"].(string)
	if balance != "20.00" {
		t.Errorf("saldo final = %s, want 20.00", balance)
	}

	_, ledger := client.do(t, http.MethodGet, "/wallets/"+walletID+"/ledger", "internal", "", "")
	if entries := ledger["entries"].([]any); len(entries) != 2 {
		t.Errorf("lancamentos = %d, want 2 (a rejeitada NAO gera ledger)", len(entries))
	}
}

// -----------------------------------------------------------------------------
// §13.3/§13.4 — Carteiras distintas em paralelo + consistência final
// -----------------------------------------------------------------------------

// TestConcurrentDistinctWallets prova o outro lado do §8: carteiras DIFERENTES
// avançam em PARALELO. O lock é por linha (§5.6 proíbe lock global), então
// operações de carteiras distintas não se bloqueiam.
