package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

func TestReconcileWallet_Consistent(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "1000.00")
	h.bet(t, seeded, "25.00", "bet-1")

	result, err := h.reconcile.Execute(context.Background(), walletports.ReconcileWalletQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
	})
	if err != nil {
		t.Fatalf("reconcile.Execute unexpected error: %v", err)
	}

	// Cenário do exemplo do §9: abertura de 1000.00 e aposta de 25.00.
	if got := result.StoredBalance.String(); got != "975.00" {
		t.Errorf("StoredBalance = %q, want %q", got, "975.00")
	}
	if got := result.CalculatedBalance.String(); got != "975.00" {
		t.Errorf("CalculatedBalance = %q, want %q", got, "975.00")
	}
	if got := result.Difference.String(); got != "0.00" {
		t.Errorf("Difference = %q, want %q (armazenado - reconstruido)", got, "0.00")
	}
	if !result.Consistent {
		t.Errorf("Consistent = false, want true")
	}
	// `checkedEntries` inclui a abertura (§9).
	if result.CheckedEntries != 2 {
		t.Errorf("CheckedEntries = %d, want 2", result.CheckedEntries)
	}
}

// TestReconcileWallet_DetectsDivergence: a reconciliação reporta a divergência, não a corrige.
func TestReconcileWallet_DetectsDivergence(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "1000.00")

	// Saldo armazenado divergente do ledger, simulando corrupção de dados.
	h.tamperWalletBalance(t, seeded.WalletID, "1234.56")

	result, err := h.reconcile.Execute(context.Background(), walletports.ReconcileWalletQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
	})
	if err != nil {
		t.Fatalf("reconcile.Execute unexpected error: %v", err)
	}

	if result.Consistent {
		t.Fatalf("Consistent = true, want false")
	}
	if got := result.StoredBalance.String(); got != "1234.56" {
		t.Errorf("StoredBalance = %q, want %q", got, "1234.56")
	}
	if got := result.CalculatedBalance.String(); got != "1000.00" {
		t.Errorf("CalculatedBalance = %q, want %q", got, "1000.00")
	}
	// difference = armazenado - reconstruido = 1234.56 - 1000.00 = 234.56
	if got := result.Difference.String(); got != "234.56" {
		t.Errorf("Difference = %q, want %q", got, "234.56")
	}
	// E a reconciliação NÃO altera nada (§9).
	if got := h.balanceOf(t, seeded.WalletID); got != "1234.56" {
		t.Errorf("saldo apos reconciliar = %q: a reconciliacao NAO pode alterar o saldo", got)
	}
}

func TestReconcileWallet_ForbiddenForProvider(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")

	_, err := h.reconcile.Execute(context.Background(), walletports.ReconcileWalletQuery{
		Principal: providerPrincipal(testProviderA),
		WalletID:  seeded.WalletID.String(),
	})
	if !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("error = %v, want ErrForbidden", err)
	}
}

// tamperWalletBalance substitui a carteira por uma versão cujo saldo não corresponde
// ao ledger, simulando corrupção de dados.
func (h *harness) tamperWalletBalance(t *testing.T, id wallet.ID, amount string) {
	t.Helper()

	original, err := (&fakeWalletRepository{store: h.store}).FindByID(context.Background(), id)
	if err != nil {
		t.Fatalf("FindByID unexpected error: %v", err)
	}
	divergentBalance, err := money.Parse(amount, money.BRL)
	if err != nil {
		t.Fatalf("money.Parse unexpected error: %v", err)
	}

	divergent, err := wallet.Rehydrate(
		id, original.PlayerID(), divergentBalance, original.Version(), original.CreatedAt(), original.UpdatedAt())
	if err != nil {
		t.Fatalf("Rehydrate unexpected error: %v", err)
	}

	h.store.mu.Lock()
	defer h.store.mu.Unlock()
	h.store.wallets[id] = divergent
}
