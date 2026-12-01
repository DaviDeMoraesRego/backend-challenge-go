package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestGetTransaction_ProviderIsolation(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")
	result := h.placeOK(t, h.operation(t, seeded.WalletID, "BET", "25.00", "tx-1"))

	t.Run("proprio_provedor_ve", func(t *testing.T) {
		view, err := h.getTransaction.Execute(context.Background(), ports.GetTransactionQuery{
			Principal:     providerPrincipal(testProviderA),
			TransactionID: result.TransactionID.String(),
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if view.ProviderID.String() != testProviderA {
			t.Errorf("ProviderID = %q, want %q", view.ProviderID, testProviderA)
		}
	})

	t.Run("outro_provedor_nao_ve", func(t *testing.T) {
		_, err := h.getTransaction.Execute(context.Background(), ports.GetTransactionQuery{
			Principal:     providerPrincipal(testProviderB),
			TransactionID: result.TransactionID.String(),
		})
		// 403, sem expor nenhum dado da transação de outro provedor.
		if !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("error = %v, want ErrForbidden", err)
		}
	})

	t.Run("servico_interno_ve_qualquer", func(t *testing.T) {
		if _, err := h.getTransaction.Execute(context.Background(), ports.GetTransactionQuery{
			Principal:     internalPrincipal(),
			TransactionID: result.TransactionID.String(),
		}); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})
}

func TestGetTransactionByExternalID(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")
	h.placeOK(t, h.operation(t, seeded.WalletID, "BET", "25.00", "tx-1"))

	t.Run("proprio_provedor", func(t *testing.T) {
		view, err := h.getByExternal.Execute(context.Background(), ports.GetTransactionByExternalIDQuery{
			Principal:             providerPrincipal(testProviderA),
			ProviderID:            testProviderA,
			ExternalTransactionID: "tx-1",
		})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if view.ExternalTransactionID.String() != "tx-1" {
			t.Errorf("ExternalTransactionID = %q, want %q", view.ExternalTransactionID, "tx-1")
		}
	})

	t.Run("provider_da_rota_diferente_do_token", func(t *testing.T) {
		// O token é do provider-a, mas a ROTA pede o provider-b: 403.
		_, err := h.getByExternal.Execute(context.Background(), ports.GetTransactionByExternalIDQuery{
			Principal:             providerPrincipal(testProviderA),
			ProviderID:            testProviderB,
			ExternalTransactionID: "tx-1",
		})
		if !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("error = %v, want ErrForbidden", err)
		}
	})
}
