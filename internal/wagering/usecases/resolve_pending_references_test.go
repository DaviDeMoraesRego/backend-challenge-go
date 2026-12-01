package usecases

import (
	"context"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
)

func TestResolvePendingReferences_ResolvesWhenReferenceArrives(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	// A REFUND chega antes da BET que ela referencia.
	refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-1"

	pending := h.placeOK(t, refund)
	if pending.State != transaction.StatePendingReference {
		t.Fatalf("State = %q, want %q", pending.State, transaction.StatePendingReference)
	}

	// --- Rodada 1: ainda antes do agendamento vencer -> NADA é varrido --------
	early, err := h.resolver.Execute(context.Background())
	if err != nil {
		t.Fatalf("resolver.Execute unexpected error: %v", err)
	}
	if early.Scanned != 0 {
		t.Errorf("Scanned = %d, want 0 (agendamento ainda nao venceu)", early.Scanned)
	}

	// --- Rodada 2: venceu, mas a referência ainda não existe -> reagenda ------
	h.clock.advance(time.Second)
	run2, err := h.resolver.Execute(context.Background())
	if err != nil {
		t.Fatalf("resolver.Execute unexpected error: %v", err)
	}
	if run2.Rescheduled != 1 {
		t.Fatalf("Rescheduled = %d, want 1 (referencia ainda ausente)", run2.Rescheduled)
	}

	// --- A BET referenciada chega (pelo caminho normal) ----------------------
	h.bet(t, w, "25.00", "bet-1")
	if got := h.balanceOf(t, w.WalletID); got != "75.00" {
		t.Fatalf("saldo apos a BET = %q, want %q", got, "75.00")
	}

	// --- Rodada 3: a referência existe e está PROCESSED -> CONCLUI -----------
	h.clock.advance(time.Hour)
	run3, err := h.resolver.Execute(context.Background())
	if err != nil {
		t.Fatalf("resolver.Execute unexpected error: %v", err)
	}
	if run3.Resolved != 1 {
		t.Fatalf("Resolved = %d, want 1", run3.Resolved)
	}

	// A devolução foi aplicada: 75.00 + 25.00.
	if got := h.balanceOf(t, w.WalletID); got != "100.00" {
		t.Errorf("saldo final = %q, want %q", got, "100.00")
	}
	// Abertura + BET + REFUND = 3 lançamentos.
	if got := h.ledgerCount(t, w.WalletID); got != 3 {
		t.Errorf("lançamentos = %d, want 3", got)
	}
	// O evento de conclusão da REFUND foi emitido na retomada (§11).
	if got := len(h.outboxByType("WagerTransactionProcessed")); got != 3 {
		t.Errorf("WagerTransactionProcessed = %d, want 3 (abertura, BET e REFUND)", got)
	}
}

// TestResolvePendingReferences_ExpiresAfterMaxAttempts: esgotado o teto de tentativas,
// finaliza como REJECTED com REFERENCE_NOT_FOUND (§7).
func TestResolvePendingReferences_ExpiresAfterMaxAttempts(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-que-nunca-chega"
	h.placeOK(t, refund)

	// O harness configura MaxAttempts = 3; cada rodada avança o relógio para vencer o
	// backoff. Acumulamos os resultados: depois que a pendência é rejeitada ela sai da
	// varredura e as rodadas seguintes voltam com zero — olhar só a última tornaria o
	// teste verde por engano.
	totalRejected := 0
	for i := 0; i < 4; i++ {
		h.clock.advance(time.Hour)
		result, err := h.resolver.Execute(context.Background())
		if err != nil {
			t.Fatalf("resolver.Execute unexpected error: %v", err)
		}
		totalRejected += result.Rejected
	}

	if totalRejected != 1 {
		t.Fatalf("Rejected = %d, want 1 (tentativas esgotadas)", totalRejected)
	}

	// O estado final é REJECTED com o código de referência não encontrada.
	tx, err := (&fakeTransactionRepository{store: h.store}).FindByProviderAndExternalID(
		context.Background(), testProviderA, "refund-1")
	if err != nil {
		t.Fatalf("FindByProviderAndExternalID unexpected error: %v", err)
	}
	if tx.State() != transaction.StateRejected {
		t.Errorf("State = %q, want %q", tx.State(), transaction.StateRejected)
	}
	if tx.FailureCode() != transaction.FailureReferenceNotFound {
		t.Errorf("FailureCode = %q, want %q", tx.FailureCode(), transaction.FailureReferenceNotFound)
	}
	// O §7 exige que a rejeição produza EVENTO.
	if got := len(h.outboxByType("WagerTransactionRejected")); got != 1 {
		t.Errorf("WagerTransactionRejected = %d, want 1", got)
	}
	// Nada foi movimentado: a devolução nunca ocorreu.
	if got := h.balanceOf(t, w.WalletID); got != "100.00" {
		t.Errorf("saldo = %q, want %q", got, "100.00")
	}
}

// TestResolvePendingReferences_BackoffGrows: o intervalo entre tentativas aumenta
// (backoff exponencial), em vez de ficar constante.
func TestResolvePendingReferences_BackoffGrows(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	refund := h.operation(t, w.WalletID, "REFUND", "25.00", "refund-1")
	refund.ReferenceExternalTransactionID = "bet-1"
	h.placeOK(t, refund)

	repository := &fakeTransactionRepository{store: h.store}

	// Primeira retomada: attempts 1 -> 2, atraso base (1s).
	h.clock.advance(time.Second)
	if _, err := h.resolver.Execute(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tx, err := repository.FindByProviderAndExternalID(context.Background(), testProviderA, "refund-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	firstDelay := tx.NextRetryAt().Sub(h.clock.Now())

	// Segunda retomada: attempts 2 -> 3, atraso dobrado (2s).
	h.clock.advance(firstDelay)
	if _, err := h.resolver.Execute(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tx, err = repository.FindByProviderAndExternalID(context.Background(), testProviderA, "refund-1")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	secondDelay := tx.NextRetryAt().Sub(h.clock.Now())

	if secondDelay <= firstDelay {
		t.Errorf("atraso nao cresceu: primeiro=%v segundo=%v", firstDelay, secondDelay)
	}
	if secondDelay != 2*firstDelay {
		t.Errorf("atraso = %v, want o dobro de %v (backoff exponencial)", secondDelay, firstDelay)
	}
}
