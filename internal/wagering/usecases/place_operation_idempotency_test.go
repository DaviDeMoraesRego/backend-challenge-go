package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestPlaceOperation_IdempotentReplay(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")

	first := h.placeOK(t, cmd)
	ledgerAfterFirst := h.ledgerCount(t, w.WalletID)
	eventsAfterFirst := len(h.outboxByType("WalletBalanceChanged"))

	second := h.placeOK(t, cmd)

	if !second.IdempotentReplay {
		t.Errorf("IdempotentReplay = false, want true no reenvio")
	}
	if first.TransactionID != second.TransactionID {
		t.Errorf("TransactionID diferente no replay: %q != %q", first.TransactionID, second.TransactionID)
	}
	if got := h.balanceOf(t, w.WalletID); got != "75.00" {
		t.Errorf("saldo = %q, want %q (o replay NAO pode debitar de novo)", got, "75.00")
	}
	if got := h.ledgerCount(t, w.WalletID); got != ledgerAfterFirst {
		t.Errorf("lançamentos = %d, want %d (replay nao gera ledger)", got, ledgerAfterFirst)
	}
	if got := len(h.outboxByType("WalletBalanceChanged")); got != eventsAfterFirst {
		t.Errorf("eventos de saldo = %d, want %d (replay nao gera evento)", got, eventsAfterFirst)
	}
}

// TestPlaceOperation_ReplayReturnsOriginalBalance: o replay devolve o saldo do
// processamento original, mesmo com movimentações posteriores (§9).
func TestPlaceOperation_ReplayReturnsOriginalBalance(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	bet := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
	first := h.placeOK(t, bet) // saldo observado: 75.00

	// Outra movimentação muda o saldo para 85.00.
	h.placeOK(t, h.operation(t, w.WalletID, "WIN", "10.00", "tx-2"))

	// O replay da PRIMEIRA operação deve devolver 75.00 (o original), e não 85.00.
	replay := h.placeOK(t, bet)

	if !replay.IdempotentReplay {
		t.Fatalf("IdempotentReplay = false, want true")
	}
	if got := replay.Balance.String(); got != first.Balance.String() {
		t.Errorf("saldo do replay = %q, want %q (saldo do processamento ORIGINAL)", got, first.Balance.String())
	}
	if got := replay.Balance.String(); got != "75.00" {
		t.Errorf("saldo do replay = %q, want %q", got, "75.00")
	}
}

func TestPlaceOperation_ConflictSameKeyDifferentPayload(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	// MESMA chave de idempotência, VALOR diferente -> conflito (§9).
	changed := h.operation(t, w.WalletID, "BET", "25.01", "tx-1")

	_, err := h.place.Execute(context.Background(), changed)
	if !errors.Is(err, ports.ErrConflict) {
		t.Errorf("error = %v, want ErrConflict", err)
	}
	// Nada foi aplicado.
	if got := h.balanceOf(t, w.WalletID); got != "75.00" {
		t.Errorf("saldo = %q, want %q", got, "75.00")
	}
}

func TestPlaceOperation_ConflictSameExternalIDDifferentKey(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	// §9: a MESMA operação (providerId, externalId) reenviada com OUTRA chave de
	// idempotência não pode ser reaplicada.
	otherKey := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
	otherKey.IdempotencyKey = "provider-a:uma-chave-nova"

	_, err := h.place.Execute(context.Background(), otherKey)
	if !errors.Is(err, ports.ErrConflict) {
		t.Errorf("error = %v, want ErrConflict", err)
	}
	if got := h.balanceOf(t, w.WalletID); got != "75.00" {
		t.Errorf("saldo = %q, want %q", got, "75.00")
	}
}

// TestPlaceOperation_HttpAndSqsProduceSameIdentity: a mesma operação por HTTP e por SQS
// é reconhecida como a mesma (hash canônico idêntico nos dois caminhos, §9/§10).
func TestPlaceOperation_HttpAndSqsProduceSameIdentity(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	// 1) Chegou por HTTP (sem inbox).
	httpCmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
	first := h.placeOK(t, httpCmd)

	// 2) A MESMA operação chega por SQS (com inbox e outro correlationId).
	sqsCmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
	sqsCmd.InboxConsumer = "wager-transactions-worker"
	sqsCmd.InboxMessageID = "msg-123"
	sqsCmd.InboxMessageHash = "hash-do-corpo"
	sqsCmd.CorrelationID = "corr-do-sqs"

	second := h.placeOK(t, sqsCmd)

	if !second.IdempotentReplay {
		t.Fatalf("IdempotentReplay = false: o SQS nao reconheceu a operacao do HTTP")
	}
	if second.TransactionID != first.TransactionID {
		t.Errorf("TransactionID = %q, want %q", second.TransactionID, first.TransactionID)
	}
	if got := h.balanceOf(t, w.WalletID); got != "75.00" {
		t.Errorf("saldo = %q, want %q (nao pode debitar duas vezes)", got, "75.00")
	}
}

func TestPlaceOperation_InboxRejectsRedeliveryWithDifferentContent(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
	cmd.InboxConsumer = "worker"
	cmd.InboxMessageID = "msg-123"
	cmd.InboxMessageHash = "hash-original"

	h.placeOK(t, cmd)

	// Mesmo `messageId` com OUTRO conteúdo: mensagem inválida (§10) — rejeição
	// permanente, que o adapter deve levar à DLQ, nunca aplicar de novo.
	tampered := cmd
	tampered.IdempotencyKey = "provider-a:outra-chave"
	tampered.ExternalTransactionID = "tx-2"
	tampered.InboxMessageHash = "hash-diferente"

	_, err := h.place.Execute(context.Background(), tampered)
	if !errors.Is(err, ports.ErrValidation) {
		t.Errorf("error = %v, want ErrValidation", err)
	}
}
