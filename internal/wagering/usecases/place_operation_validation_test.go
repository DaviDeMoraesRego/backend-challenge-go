package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func TestPlaceOperation_RejectsOpeningFromExternalChannel(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	// §6.3: OPENING é interno e deve ser REJEITADO quando vem por HTTP/SQS.
	_, err := h.place.Execute(context.Background(), h.operation(t, w.WalletID, "OPENING", "25.00", "tx-1"))
	if !errors.Is(err, ports.ErrValidation) {
		t.Errorf("error = %v, want ErrValidation", err)
	}
}

func TestPlaceOperation_RejectsUnknownKind(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	_, err := h.place.Execute(context.Background(), h.operation(t, w.WalletID, "CASHOUT", "25.00", "tx-1"))
	if !errors.Is(err, ports.ErrValidation) {
		t.Errorf("error = %v, want ErrValidation", err)
	}
}

func TestPlaceOperation_Authorization(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")

	t.Run("provedor_nao_opera_em_nome_de_outro", func(t *testing.T) {
		cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-1")
		// O token diz provider-b, o payload diz provider-a.
		cmd.Principal = providerPrincipal(testProviderB)

		_, err := h.place.Execute(context.Background(), cmd)
		if !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("error = %v, want ErrForbidden", err)
		}
		if got := h.balanceOf(t, w.WalletID); got != "100.00" {
			t.Errorf("saldo = %q: acesso negado NAO pode ter efeito financeiro", got)
		}
	})

	t.Run("servico_interno_autorizado", func(t *testing.T) {
		cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-2")
		// O SQS usa identidade INTERNA: o controle de acesso é do broker (§2).
		cmd.Principal = internalPrincipal()

		if _, err := h.place.Execute(context.Background(), cmd); err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("escopo_desconhecido", func(t *testing.T) {
		cmd := h.operation(t, w.WalletID, "BET", "25.00", "tx-3")
		cmd.Principal = ports.Principal{Scope: ports.Scope("admin")}

		_, err := h.place.Execute(context.Background(), cmd)
		if !errors.Is(err, ports.ErrForbidden) {
			t.Errorf("error = %v, want ErrForbidden", err)
		}
	})
}
