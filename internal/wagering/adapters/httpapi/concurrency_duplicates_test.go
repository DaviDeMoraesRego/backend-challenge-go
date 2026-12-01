//go:build integration

package httpapi_test

import (
	"fmt"
	"net/http"
	"sync"
	"testing"
)

func TestConcurrentDuplicateBets(t *testing.T) {
	server := newTestServer(t)
	client := apiClient{server: server}

	playerID := "0192f28f-5dc0-7d58-bdb2-814ad6a0f4a1"
	walletID := client.openWallet(t, playerID, "100.00")

	const attempts = 50

	var (
		wg        sync.WaitGroup
		mu        sync.Mutex
		processed int
		replays   int
		failures  []string
	)

	for i := 0; i < attempts; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()

			status, response := client.do(t, http.MethodPost, "/wagering/transactions", "provider-a",
				betBody(playerID, walletID, "bet-race-1", "25.00"), "provider-a:bet-race-1")

			mu.Lock()
			defer mu.Unlock()

			if status != http.StatusOK {
				failures = append(failures, fmt.Sprintf("status %d: %v", status, response))
				return
			}
			if replay, ok := response["idempotentReplay"].(bool); ok && replay {
				replays++
				return
			}
			processed++
		}()
	}
	wg.Wait()

	if len(failures) > 0 {
		t.Fatalf("requisicoes falharam: %v", failures)
	}
	// Exatamente UMA aplicação real.
	if processed != 1 {
		t.Errorf("operacoes aplicadas = %d, want 1 (a idempotencia deve barrar as demais)", processed)
	}
	if replays != attempts-1 {
		t.Errorf("replays = %d, want %d", replays, attempts-1)
	}

	// O saldo comprova: 100.00 - 25.00, e não 100.00 - 25.00*50.
	_, wallet := client.do(t, http.MethodGet, "/wallets/"+walletID, "internal", "", "")
	balance := wallet["balance"].(map[string]any)["amount"].(string)
	if balance != "75.00" {
		t.Errorf("saldo = %s, want 75.00 (movimentacao duplicada detectada)", balance)
	}

	// E o ledger tem DOIS lançamentos: abertura + a única aposta efetivada.
	status, ledger := client.do(t, http.MethodGet, "/wallets/"+walletID+"/ledger", "internal", "", "")
	if status != http.StatusOK {
		t.Fatalf("extrato devolveu %d", status)
	}
	entries := ledger["entries"].([]any)
	if len(entries) != 2 {
		t.Errorf("lancamentos = %d, want 2 (abertura + uma unica aposta)", len(entries))
	}
}

// -----------------------------------------------------------------------------
// §8/§13.2 — A DISPUTA das duas apostas de 80.00 sobre saldo de 100.00
// -----------------------------------------------------------------------------

// TestConcurrentTwoBetsDispute reproduz, com CONCORRÊNCIA REAL, o cenário
// obrigatório do §8: duas apostas DIFERENTES de 80.00 disparadas ao mesmo tempo
// sobre uma carteira com 100.00.
//
// Resultado exigido: UMA processada, UMA rejeitada por saldo, saldo final de
// 20.00 e UM ÚNICO débito no ledger.
