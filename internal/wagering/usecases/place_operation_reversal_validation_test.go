package usecases

import (
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
)

func TestPlaceOperation_ReversalValidation(t *testing.T) {
	t.Run("refund_de_win_nao_e_permitido", func(t *testing.T) {
		h := newHarness(t)
		w := h.seedWallet(t, "100.00")
		h.placeOK(t, h.operation(t, w.WalletID, "WIN", "50.00", "win-1"))

		refund := h.operation(t, w.WalletID, "REFUND", "50.00", "refund-1")
		refund.ReferenceExternalTransactionID = "win-1"

		result := h.placeOK(t, refund)
		if result.FailureCode != transaction.FailureReferenceKindNotAllowed {
			t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureReferenceKindNotAllowed)
		}
	})

	t.Run("valor_diferente_do_referenciado", func(t *testing.T) {
		h := newHarness(t)
		w := h.seedWallet(t, "100.00")
		h.bet(t, w, "25.00", "bet-1")

		refund := h.operation(t, w.WalletID, "REFUND", "10.00", "refund-1")
		refund.ReferenceExternalTransactionID = "bet-1"

		result := h.placeOK(t, refund)
		if result.FailureCode != transaction.FailureAmountMismatch {
			t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureAmountMismatch)
		}
	})

	t.Run("duas_reversoes_da_mesma_referencia", func(t *testing.T) {
		h := newHarness(t)
		w := h.seedWallet(t, "100.00")
		h.bet(t, w, "25.00", "bet-1")

		refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
		refund.ReferenceExternalTransactionID = "bet-1"
		h.placeOK(t, refund)

		// §7: "Garanta que uma referência não receba duas reversões bem-sucedidas."
		second := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-2")
		second.ReferenceExternalTransactionID = "bet-1"

		result := h.placeOK(t, second)
		if result.FailureCode != transaction.FailureDuplicateReversal {
			t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureDuplicateReversal)
		}
		// O saldo não pode ter sido devolvido duas vezes.
		if got := h.balanceOf(t, w.WalletID); got != "100.00" {
			t.Errorf("saldo = %q, want %q", got, "100.00")
		}
	})
}

// TestPlaceOperation_ReversalBeforeReference prova o cenário do §3: a reversão
// chega ANTES da transação que ela referencia.
func TestPlaceOperation_ReversalBeforeReference(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-que-nao-chegou"

	result := h.placeOK(t, refund)

	if result.State != transaction.StatePendingReference {
		t.Fatalf("State = %q, want %q", result.State, transaction.StatePendingReference)
	}
	if result.FailureCode != transaction.FailureReferenceNotFound {
		t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureReferenceNotFound)
	}
	// §7: a pendência é PERSISTIDA e ganha evento próprio (§11).
	if got := len(h.outboxByType("WagerTransactionPendingReference")); got != 1 {
		t.Errorf("WagerTransactionPendingReference = %d, want 1", got)
	}
	// Nada foi movimentado.
	if got := h.balanceOf(t, w.WalletID); got != "100.00" {
		t.Errorf("saldo = %q, want %q", got, "100.00")
	}
}

// TestPlaceOperation_ReferenceRejectedIsDefinitive prova que uma referência que
// terminou SEM sucesso leva a rejeição imediata — esperar seria esperar para
// sempre.
func TestPlaceOperation_ReferenceRejectedIsDefinitive(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	// BET que será rejeitada por saldo insuficiente.
	rejected := h.placeOK(t, h.operation(t, w.WalletID, "BET", "999.00", "bet-1"))
	if rejected.State != transaction.StateRejected {
		t.Fatalf("preparacao invalida: BET deveria ser rejeitada")
	}

	refund := h.operation(t, w.WalletID, "REFUND", "999.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-1"

	result := h.placeOK(t, refund)
	if result.FailureCode != transaction.FailureReferenceNotProcessed {
		t.Errorf("FailureCode = %q, want %q", result.FailureCode, transaction.FailureReferenceNotProcessed)
	}
}

// TestPlaceOperation_OutboxEnvelope: envelope no topo, `data` tipado e valores
// monetários como string decimal (§11).
