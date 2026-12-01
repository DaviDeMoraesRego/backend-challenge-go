package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

func TestGetWallet(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")

	view, err := h.getWallet.Execute(context.Background(), walletports.GetWalletQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
	})
	if err != nil {
		t.Fatalf("getWallet.Execute unexpected error: %v", err)
	}

	if view.WalletID != seeded.WalletID {
		t.Errorf("WalletID = %q, want %q", view.WalletID, seeded.WalletID)
	}
	if got := view.Balance.String(); got != "100.00" {
		t.Errorf("Balance = %q, want %q", got, "100.00")
	}
	if view.Version != 1 {
		t.Errorf("Version = %d, want 1", view.Version)
	}
}

// TestGetWallet_ForbiddenForProvider: operações de carteira são restritas ao serviço
// interno (§2).
func TestGetWallet_ForbiddenForProvider(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")

	_, err := h.getWallet.Execute(context.Background(), walletports.GetWalletQuery{
		Principal: providerPrincipal(testProviderA),
		WalletID:  seeded.WalletID.String(),
	})
	if !errors.Is(err, ports.ErrForbidden) {
		t.Errorf("error = %v, want ErrForbidden", err)
	}
}

func TestGetWallet_NotFound(t *testing.T) {
	h := newHarness(t)

	_, err := h.getWallet.Execute(context.Background(), walletports.GetWalletQuery{
		Principal: internalPrincipal(),
		WalletID:  "id-inexistente",
	})
	if !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}

// TestGetLedger_CursorPagination: cursor = id do último lançamento entregue; "limit+1"
// sinaliza a próxima página sem COUNT(*).
