package usecases

import (
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
)

func TestPlaceOperation_RefundReturnsBet(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")
	h.bet(t, w, "25.00", "bet-1")

	refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-1"

	result := h.placeOK(t, refund)

	if result.State != transaction.StateProcessed {
		t.Fatalf("State = %q, want %q (%s)", result.State, transaction.StateProcessed, result.FailureCode)
	}
	if got := result.Balance.String(); got != "100.00" {
		t.Errorf("saldo = %q, want %q (devolucao integral)", got, "100.00")
	}
}

func TestPlaceOperation_RollbackUndoesBet(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")
	h.bet(t, w, "25.00", "bet-1")

	rollback := h.operation(t, w.WalletID, "ROLLBACK", "25.00", "rollback-1")
	rollback.ReferenceExternalTransactionID = "bet-1"

	result := h.placeOK(t, rollback)

	if result.State != transaction.StateProcessed {
		t.Fatalf("State = %q, want %q (%s)", result.State, transaction.StateProcessed, result.FailureCode)
	}
	// Desfazer um DÉBITO é um CRÉDITO: 75.00 + 25.00 = 100.00.
	if got := result.Balance.String(); got != "100.00" {
		t.Errorf("saldo = %q, want %q", got, "100.00")
	}
}

// TestPlaceOperation_RollbackOfWinNeedsBalance: a reversão que não consegue debitar usa
// código próprio, diferente de "aposta sem saldo" (§7).
func TestPlaceOperation_RollbackOfWinNeedsBalance(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	// WIN de 150 (saldo 250) e depois aposta de 240 (saldo 10).
	h.placeOK(t, h.operation(t, w.WalletID, "WIN", "150.00", "win-1"))
	h.bet(t, w, "240.00", "bet-1")
	if got := h.balanceOf(t, w.WalletID); got != "10.00" {
		t.Fatalf("saldo preparado = %q, want %q", got, "10.00")
	}

	// Desfazer o WIN exigiria debitar 150 com apenas 10 disponíveis.
	rollback := h.operation(t, w.WalletID, "ROLLBACK", "150.00", "rollback-1")
	rollback.ReferenceExternalTransactionID = "win-1"

	result := h.placeOK(t, rollback)

	if result.State != transaction.StateRejected {
		t.Fatalf("State = %q, want %q", result.State, transaction.StateRejected)
	}
	// §7: código DIFERENTE do usado em "aposta sem saldo".
	if result.FailureCode != transaction.FailureReversalInsufficientFunds {
		t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureReversalInsufficientFunds)
	}
	if result.FailureCode == transaction.FailureBetInsufficientFunds {
		t.Errorf("o codigo de reversao NAO pode ser igual ao de aposta sem saldo (§7)")
	}
}
