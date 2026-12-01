package transaction

import (
	"testing"
)

func TestFailureCodeClassification(t *testing.T) {
	t.Run("codigos_de_saldo_sao_distintos", func(t *testing.T) {
		// §7: o código de "reversão sem saldo" deve ser DIFERENTE do de
		// "aposta sem saldo".
		if FailureBetInsufficientFunds == FailureReversalInsufficientFunds {
			t.Errorf("os codigos de saldo devem ser distintos")
		}
		if !FailureBetInsufficientFunds.IsValid() || !FailureReversalInsufficientFunds.IsValid() {
			t.Errorf("codigos de saldo devem pertencer a lista fechada")
		}
	})

	t.Run("corrigiveis", func(t *testing.T) {
		correctable := []FailureCode{
			FailureInvalidAmount,
			FailureInvalidKind,
			FailureCurrencyMismatch,
			FailureAmountMismatch,
			FailureReferenceMismatch,
			FailureReferenceNotFound,
			FailureReferenceStillPending,
		}
		for _, code := range correctable {
			if !code.IsCorrectable() {
				t.Errorf("%s deveria ser corrigivel", code)
			}
		}
	})

	t.Run("definitivos", func(t *testing.T) {
		definitive := []FailureCode{
			FailureBetInsufficientFunds,
			FailureReversalInsufficientFunds,
			FailureDuplicateReversal,
			FailureReferenceKindNotAllowed,
			FailureReferenceNotProcessed,
			FailureWalletNotFound,
			FailureIdempotencyConflict,
			FailureInternal,
		}
		for _, code := range definitive {
			if code.IsCorrectable() {
				t.Errorf("%s deveria ser definitivo", code)
			}
		}
	})

	t.Run("codigo_inventado_invalido", func(t *testing.T) {
		if FailureCode("NAO_EXISTE").IsValid() {
			t.Errorf("codigo fora da lista fechada deve ser invalido")
		}
	})
}
