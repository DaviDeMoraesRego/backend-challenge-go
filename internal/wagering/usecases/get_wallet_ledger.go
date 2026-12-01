package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

var _ walletports.GetWalletLedger = (*GetWalletLedgerService)(nil)

// GetWalletLedgerService implementa GET /wallets/:walletId/ledger (§9).
type GetWalletLedgerService struct {
	uow ports.UnitOfWork
}

func NewGetWalletLedgerService(uow ports.UnitOfWork) *GetWalletLedgerService {
	return &GetWalletLedgerService{uow: uow}
}

// Execute devolve uma página do extrato, ordenada por `id` crescente.
//
// Cursor em vez de OFFSET: em ledger append-only, OFFSET repete/pula registros quando
// entram lançamentos durante a navegação e fica mais caro quanto maior o offset. O
// cursor por `id` é marcador estável no tempo e usa o índice (wallet_id, id) em range
// scan. Técnica do "limit+1": uma linha a mais indica próxima página sem COUNT(*).
func (s *GetWalletLedgerService) Execute(ctx context.Context, query walletports.GetLedgerQuery) (walletports.LedgerPage, error) {
	if err := requireInternal(query.Principal, "ledger lookup"); err != nil {
		return walletports.LedgerPage{}, err
	}
	walletID, err := walletIDFromString(query.WalletID)
	if err != nil {
		return walletports.LedgerPage{}, err
	}
	limit := normalizeLimit(query.Limit)

	var page walletports.LedgerPage
	err = s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		// A carteira precisa existir: sem esta checagem, uma carteira inexistente
		// devolveria 200 com lista vazia — indistinguível de "sem lançamentos".
		if _, err := scope.Wallets().FindByID(txCtx, walletID); err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return fmt.Errorf("%w: wallet %s", ports.ErrNotFound, walletID)
			}
			return err
		}

		entries, err := scope.Ledger().ListByWallet(txCtx, walletID, query.Cursor, limit+1)
		if err != nil {
			return err
		}

		hasMore := len(entries) > limit
		if hasMore {
			entries = entries[:limit] // descarta o "espiador" da próxima página
		}

		views := make([]walletports.LedgerEntryView, 0, len(entries))
		for _, entry := range entries {
			views = append(views, ledgerEntryView(entry))
		}
		page.Entries = views
		if hasMore && len(views) > 0 {
			// O cursor é o ID do ÚLTIMO lançamento entregue: opaco para o cliente
			// (ele não deve interpretar o valor, apenas devolvê-lo).
			page.NextCursor = views[len(views)-1].ID
		}
		return nil
	})
	if err != nil {
		return walletports.LedgerPage{}, err
	}
	return page, nil
}

// ledgerEntryView projeta um lançamento do domínio para a resposta.
func ledgerEntryView(entry *ledger.Entry) walletports.LedgerEntryView {
	return walletports.LedgerEntryView{
		ID:            entry.ID(),
		TransactionID: entry.TransactionID(),
		Direction:     entry.Direction(),
		Amount:        entry.Amount(),
		BalanceBefore: entry.BalanceBefore(),
		BalanceAfter:  entry.BalanceAfter(),
		CreatedAt:     entry.CreatedAt(),
	}
}
