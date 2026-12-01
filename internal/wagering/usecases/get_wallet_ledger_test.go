package usecases

import (
	"context"
	"errors"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

func TestGetLedger_CursorPagination(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")
	h.bet(t, seeded, "10.00", "bet-1")
	h.bet(t, seeded, "20.00", "bet-2")
	// Total de lançamentos: abertura + 2 apostas = 3.

	first, err := h.getLedger.Execute(context.Background(), walletports.GetLedgerQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
		Limit:     2,
	})
	if err != nil {
		t.Fatalf("getLedger.Execute unexpected error: %v", err)
	}

	if len(first.Entries) != 2 {
		t.Fatalf("primeira pagina = %d entradas, want 2", len(first.Entries))
	}
	if first.NextCursor == 0 {
		t.Fatalf("NextCursor = 0, want o id do ultimo lancamento (ha proxima pagina)")
	}
	if first.NextCursor != first.Entries[1].ID {
		t.Errorf("NextCursor = %d, want %d (id do ultimo entregue)", first.NextCursor, first.Entries[1].ID)
	}

	second, err := h.getLedger.Execute(context.Background(), walletports.GetLedgerQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
		Cursor:    first.NextCursor,
		Limit:     2,
	})
	if err != nil {
		t.Fatalf("getLedger.Execute unexpected error: %v", err)
	}

	if len(second.Entries) != 1 {
		t.Fatalf("segunda pagina = %d entradas, want 1", len(second.Entries))
	}
	// Última página: não há mais cursor.
	if second.NextCursor != 0 {
		t.Errorf("NextCursor = %d, want 0 (ultima pagina)", second.NextCursor)
	}
	// Nenhum lançamento repetido entre as páginas: é isto que o cursor por id
	// garante e o OFFSET não garantiria.
	if second.Entries[0].ID <= first.Entries[1].ID {
		t.Errorf("segunda pagina sobrepos a primeira: %d <= %d", second.Entries[0].ID, first.Entries[1].ID)
	}
}

func TestGetLedger_AppliesLimitCeiling(t *testing.T) {
	h := newHarness(t)
	seeded := h.seedWallet(t, "100.00")

	// Pedir um limite absurdo não pode varrer a tabela inteira: a aplicação
	// aplica um teto.
	page, err := h.getLedger.Execute(context.Background(), walletports.GetLedgerQuery{
		Principal: internalPrincipal(),
		WalletID:  seeded.WalletID.String(),
		Limit:     1_000_000,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(page.Entries) > maxLedgerLimit {
		t.Errorf("entradas = %d, want no maximo %d", len(page.Entries), maxLedgerLimit)
	}
}

func TestGetLedger_WalletNotFound(t *testing.T) {
	h := newHarness(t)

	_, err := h.getLedger.Execute(context.Background(), walletports.GetLedgerQuery{
		Principal: internalPrincipal(),
		WalletID:  "id-inexistente",
	})
	if !errors.Is(err, ports.ErrNotFound) {
		t.Errorf("error = %v, want ErrNotFound", err)
	}
}
