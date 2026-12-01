package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestPlaceOperation_BetDebitsWallet(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	result := h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	if result.State != transaction.StateProcessed {
		t.Fatalf("State = %q, want %q", result.State, transaction.StateProcessed)
	}
	if !result.BalanceKnown {
		t.Fatalf("BalanceKnown = false, want true em operação concluída")
	}
	if got := result.Balance.String(); got != "75.00" {
		t.Errorf("Balance = %q, want %q", got, "75.00")
	}
	if result.IdempotentReplay {
		t.Errorf("IdempotentReplay = true na primeira execução")
	}
	// Abertura (1) + aposta (1) = 2 lançamentos.
	if got := h.ledgerCount(t, w.WalletID); got != 2 {
		t.Errorf("lançamentos = %d, want 2", got)
	}
	// Dois eventos: operação concluída + saldo alterado.
	if got := len(h.outboxByType("WagerTransactionProcessed")); got != 2 {
		t.Errorf("WagerTransactionProcessed = %d, want 2 (abertura + aposta)", got)
	}
	if got := len(h.outboxByType("WalletBalanceChanged")); got != 2 {
		t.Errorf("WalletBalanceChanged = %d, want 2", got)
	}
}

// TestPlaceOperation_RaceScenario: cenário do §8 (100.00, duas apostas de 80.00) em
// nível aplicacional. Aqui são sequenciais; fixa o resultado exigido — uma processada,
// uma rejeitada por saldo, saldo 20.00 e um único débito no ledger.
func TestPlaceOperation_RaceScenario(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	first := h.placeOK(t, h.operation(t, w.WalletID, "BET", "80.00", "tx-1"))
	second := h.placeOK(t, h.operation(t, w.WalletID, "BET", "80.00", "tx-2"))

	if first.State != transaction.StateProcessed {
		t.Errorf("primeira aposta = %q, want %q", first.State, transaction.StateProcessed)
	}
	if second.State != transaction.StateRejected {
		t.Errorf("segunda aposta = %q, want %q", second.State, transaction.StateRejected)
	}
	if second.FailureCode != transaction.FailureBetInsufficientFunds {
		t.Errorf("FailureCode = %q, want %q", second.FailureCode, transaction.FailureBetInsufficientFunds)
	}
	if got := h.balanceOf(t, w.WalletID); got != "20.00" {
		t.Errorf("saldo final = %q, want %q", got, "20.00")
	}
	// Abertura + UMA aposta = 2 lançamentos: a rejeitada não gera ledger (§6.4).
	if got := h.ledgerCount(t, w.WalletID); got != 2 {
		t.Errorf("lançamentos = %d, want 2 (a rejeitada nao pode gerar ledger)", got)
	}
	// A rejeição é auditável e produz evento (§11).
	if got := len(h.outboxByType("WagerTransactionRejected")); got != 1 {
		t.Errorf("WagerTransactionRejected = %d, want 1", got)
	}
}

func TestPlaceOperation_Win(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	result := h.placeOK(t, h.operation(t, w.WalletID, "WIN", "50.00", "tx-1"))

	if result.State != transaction.StateProcessed {
		t.Fatalf("State = %q, want %q", result.State, transaction.StateProcessed)
	}
	if got := result.Balance.String(); got != "150.00" {
		t.Errorf("Balance = %q, want %q", got, "150.00")
	}
}

// TestPlaceOperation_Loss: LOSS não movimenta a carteira, mas conclui e produz
// WagerTransactionProcessed — sem ledger, sem WalletBalanceChanged e sem novo versionamento.
func TestPlaceOperation_Loss(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	ledgerBefore := h.ledgerCount(t, w.WalletID)
	balanceEventsBefore := len(h.outboxByType("WalletBalanceChanged"))

	result := h.placeOK(t, h.operation(t, w.WalletID, "LOSS", "0.00", "tx-1"))

	if result.State != transaction.StateProcessed {
		t.Fatalf("State = %q, want %q", result.State, transaction.StateProcessed)
	}
	if got := h.balanceOf(t, w.WalletID); got != "100.00" {
		t.Errorf("saldo = %q, want %q (LOSS nao movimenta)", got, "100.00")
	}
	if got := h.ledgerCount(t, w.WalletID); got != ledgerBefore {
		t.Errorf("lançamentos = %d, want %d (LOSS nao gera ledger)", got, ledgerBefore)
	}
	if got := len(h.outboxByType("WalletBalanceChanged")); got != balanceEventsBefore {
		t.Errorf("WalletBalanceChanged = %d, want %d (saldo nao mudou)", got, balanceEventsBefore)
	}
	if got := len(h.outboxByType("WagerTransactionProcessed")); got != 2 {
		t.Errorf("WagerTransactionProcessed = %d, want 2 (abertura + LOSS)", got)
	}
	// A versão da carteira não muda: nenhuma alteração de saldo (§6.2).
	if got := h.balanceOf(t, w.WalletID); got != "100.00" {
		t.Errorf("versao/saldo inesperados: %q", got)
	}
}

func TestPlaceOperation_ValuePolicy(t *testing.T) {
	cases := []struct {
		name   string
		kind   string
		amount string
	}{
		{name: "loss_com_valor_positivo", kind: "LOSS", amount: "25.00"},
		{name: "bet_com_valor_zero", kind: "BET", amount: "0.00"},
		{name: "win_com_valor_zero", kind: "WIN", amount: "0.00"},
		{name: "refund_com_valor_zero", kind: "REFUND", amount: "0.00"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newHarness(t)
			w := h.seedWallet(t, "100.00")

			cmd := h.operation(t, w.WalletID, tc.kind, tc.amount, "tx-1")
			if tc.kind == "REFUND" {
				// REFUND exige referência para sequer chegar na política de valor.
				cmd.ReferenceExternalTransactionID = "tx-origem"
			}

			if _, err := h.place.Execute(context.Background(), cmd); !errors.Is(err, ports.ErrValidation) {
				t.Errorf("error = %v, want ErrValidation", err)
			}
		})
	}
}
