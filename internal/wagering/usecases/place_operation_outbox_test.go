package usecases

import (
	"testing"
)

func TestPlaceOperation_OutboxEnvelope(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	balanceEvents := h.outboxByType("WalletBalanceChanged")
	if len(balanceEvents) != 2 {
		t.Fatalf("WalletBalanceChanged = %d, want 2", len(balanceEvents))
	}
	betEvent := balanceEvents[1] // o segundo é o da aposta

	payloadContains(t, betEvent, `"eventType":"WalletBalanceChanged"`)
	payloadContains(t, betEvent, `"direction":"DEBIT"`)
	payloadContains(t, betEvent, `"amount":"25.00"`)
	// Saldos são OBJETOS Money (valor + moeda), não strings soltas — é assim que
	// o §11 define o payload, e é o que garante que a moeda viaje junto.
	payloadContains(t, betEvent, `"balanceBefore":{"amount":"100.00","currency":"BRL"}`)
	payloadContains(t, betEvent, `"balanceAfter":{"amount":"75.00","currency":"BRL"}`)
	payloadContains(t, betEvent, `"walletVersion":2`)
	// aggregateId do evento de saldo é a CARTEIRA, não a transação.
	if betEvent.AggregateID != w.WalletID.String() {
		t.Errorf("AggregateID = %q, want %q", betEvent.AggregateID, w.WalletID.String())
	}
	if betEvent.AggregateType != "Wallet" {
		t.Errorf("AggregateType = %q, want %q", betEvent.AggregateType, "Wallet")
	}
}
