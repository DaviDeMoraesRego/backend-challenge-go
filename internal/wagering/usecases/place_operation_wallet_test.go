package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func TestPlaceOperation_WalletGuards(t *testing.T) {
	t.Run("carteira_inexistente", func(t *testing.T) {
		h := newHarness(t)
		h.seedWallet(t, "100.00")
		before := len(h.store.transactions) // já contém o OPENING da abertura

		// Carteira inexistente é 404, não rejeição persistida (wallet_id tem FK).
		cmd := h.operation(t, wallet.ID("id-inexistente"), "BET", "25.00", "tx-1")
		_, err := h.place.Execute(context.Background(), cmd)
		if !errors.Is(err, ports.ErrNotFound) {
			t.Fatalf("error = %v, want ErrNotFound", err)
		}
		if len(h.store.transactions) != before {
			t.Errorf("transacoes persistidas = %d, want %d (nada novo)", len(h.store.transactions), before)
		}
	})

	t.Run("jogador_diferente_da_carteira", func(t *testing.T) {
		h := newHarness(t)
		w := h.seedWallet(t, "100.00")

		cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
		cmd.PlayerID = "0192f28f-0000-7000-8000-000000000099"

		result := h.placeOK(t, cmd)
		if result.FailureCode != transaction.FailureWalletNotFound {
			t.Errorf("FailureCode = %q, want %q (nao vazamos que a carteira existe para outro jogador)",
				result.FailureCode, transaction.FailureWalletNotFound)
		}
	})

	t.Run("moeda_incompativel", func(t *testing.T) {
		h := newHarness(t)
		w := h.seedWallet(t, "100.00")

		cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
		cmd.Currency = "USD"

		result := h.placeOK(t, cmd)
		if result.FailureCode != transaction.FailureCurrencyMismatch {
			t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureCurrencyMismatch)
		}
	})
}

// bet executa uma BET e exige que ela seja processada.
func (h *harness) bet(t *testing.T, w ports.OpenWalletResult, amount, externalID string) {
	t.Helper()
	result := h.placeOK(t, h.operation(t, w.WalletID, "BET", amount, externalID))
	if result.State != transaction.StateProcessed {
		t.Fatalf("BET %s deveria ser processada, got %q (%s)", externalID, result.State, result.FailureCode)
	}
}
