package transaction

import (
	"errors"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func TestTransitions(t *testing.T) {
	t.Run("processar_e_nao_reprocessar", func(t *testing.T) {
		tx := mustExternal(t, KindBet, "25.00", nil)

		if err := tx.MarkProcessed(mustMoney(t, "975.00", money.BRL), txTime); err != nil {
			t.Fatalf("MarkProcessed unexpected error: %v", err)
		}
		if !tx.IsTerminal() {
			t.Errorf("IsTerminal() = false apos PROCESSED")
		}
		// §6.3: estado terminal não transiciona — nem para si mesmo.
		// Replay consulta o resultado persistido, NÃO reaplica.
		if err := tx.MarkProcessed(mustMoney(t, "975.00", money.BRL), txTime); !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("segundo MarkProcessed error = %v, want ErrInvalidTransition", err)
		}
	})

	t.Run("rejeitar_com_codigo", func(t *testing.T) {
		tx := mustExternal(t, KindBet, "25.00", nil)

		if err := tx.MarkRejected(FailureBetInsufficientFunds, txTime); err != nil {
			t.Fatalf("MarkRejected unexpected error: %v", err)
		}
		if tx.State() != StateRejected {
			t.Errorf("State() = %q, want %q", tx.State(), StateRejected)
		}
		if tx.FailureCode() != FailureBetInsufficientFunds {
			t.Errorf("FailureCode() = %q, want %q", tx.FailureCode(), FailureBetInsufficientFunds)
		}
	})

	t.Run("rejeitar_com_codigo_invalido", func(t *testing.T) {
		tx := mustExternal(t, KindBet, "25.00", nil)

		if err := tx.MarkRejected(FailureCode("INVENTADO"), txTime); !errors.Is(err, ErrInvalidFailureCode) {
			t.Errorf("error = %v, want ErrInvalidFailureCode", err)
		}
		// Estado intacto após tentativa inválida.
		if tx.State() != StatePending {
			t.Errorf("State() = %q, want %q", tx.State(), StatePending)
		}
	})

	t.Run("falhar_permanentemente", func(t *testing.T) {
		tx := mustExternal(t, KindWin, "25.00", nil)

		if err := tx.MarkFailed(FailureInternal, txTime); err != nil {
			t.Fatalf("MarkFailed unexpected error: %v", err)
		}
		if tx.State() != StateFailed {
			t.Errorf("State() = %q, want %q", tx.State(), StateFailed)
		}
	})

	t.Run("pending_reference_rearma_espera", func(t *testing.T) {
		tx := mustExternal(t, KindRefund, "25.00", nil)
		first := txTime.Add(2 * time.Second)

		if err := tx.MarkPendingReference(FailureReferenceNotFound, first, txTime); err != nil {
			t.Fatalf("primeiro MarkPendingReference unexpected error: %v", err)
		}
		if tx.State() != StatePendingReference {
			t.Errorf("State() = %q, want %q", tx.State(), StatePendingReference)
		}
		if tx.Attempts() != 1 {
			t.Errorf("Attempts() = %d, want 1", tx.Attempts())
		}

		// Segunda tentativa: rearma a espera (auto-transição permitida).
		second := first.Add(4 * time.Second)
		if err := tx.MarkPendingReference(FailureReferenceNotFound, second, first); err != nil {
			t.Fatalf("segundo MarkPendingReference unexpected error: %v", err)
		}
		if tx.Attempts() != 2 {
			t.Errorf("Attempts() = %d, want 2", tx.Attempts())
		}
		if !tx.NextRetryAt().Equal(second) {
			t.Errorf("NextRetryAt() = %v, want %v", tx.NextRetryAt(), second)
		}

		// E ainda pode concluir a partir de PENDING_REFERENCE.
		if err := tx.MarkProcessed(mustMoney(t, "975.00", money.BRL), second); err != nil {
			t.Fatalf("MarkProcessed a partir de PENDING_REFERENCE error: %v", err)
		}
	})

	t.Run("terminal_nao_vai_para_pending_reference", func(t *testing.T) {
		tx := mustExternal(t, KindBet, "25.00", nil)
		if err := tx.MarkRejected(FailureBetInsufficientFunds, txTime); err != nil {
			t.Fatalf("MarkRejected unexpected error: %v", err)
		}

		err := tx.MarkPendingReference(FailureReferenceNotFound, txTime.Add(time.Minute), txTime)
		if !errors.Is(err, ErrInvalidTransition) {
			t.Errorf("error = %v, want ErrInvalidTransition", err)
		}
	})

	t.Run("anexar_referencia_resolvida", func(t *testing.T) {
		tx := mustExternal(t, KindRefund, "25.00", nil)

		referenceID := ID("0192f200-0000-7000-8000-000000000001")
		if err := tx.AttachResolvedReference(referenceID, txTime); err != nil {
			t.Fatalf("AttachResolvedReference unexpected error: %v", err)
		}
		if !tx.HasResolvedReference() {
			t.Errorf("HasResolvedReference() = false, want true")
		}
		if got := tx.ReferenceTransactionID().Value; got != referenceID {
			t.Errorf("ReferenceTransactionID = %q, want %q", got, referenceID)
		}
	})

	t.Run("nil_receiver_nao_faz_panic", func(t *testing.T) {
		var tx *Transaction

		if err := tx.MarkProcessed(mustMoney(t, "1.00", money.BRL), txTime); !errors.Is(err, ErrUninitialized) {
			t.Errorf("MarkProcessed error = %v, want ErrUninitialized", err)
		}
		if err := tx.MarkRejected(FailureInternal, txTime); !errors.Is(err, ErrUninitialized) {
			t.Errorf("MarkRejected error = %v, want ErrUninitialized", err)
		}
	})
}

// TestRehydrate valida a reconstrução a partir do estado persistido (§6).
