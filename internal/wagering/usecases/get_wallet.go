package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

var _ walletports.GetWallet = (*GetWalletService)(nil)

// GetWalletService implementa GET /wallets/:walletId (§9).
type GetWalletService struct {
	uow ports.UnitOfWork
}

func NewGetWalletService(uow ports.UnitOfWork) *GetWalletService {
	return &GetWalletService{uow: uow}
}

// Execute devolve a projeção da carteira. Passa por `uow.Execute` (transação de
// leitura) para uma visão consistente: fora dela, poderia ler o saldo antes de um
// commit e a versão depois — estado que nunca existiu no banco.
func (s *GetWalletService) Execute(ctx context.Context, query walletports.GetWalletQuery) (walletports.WalletView, error) {
	if err := requireInternal(query.Principal, "wallet lookup"); err != nil {
		return walletports.WalletView{}, err
	}
	walletID, err := walletIDFromString(query.WalletID)
	if err != nil {
		return walletports.WalletView{}, err
	}

	var view walletports.WalletView
	err = s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		w, err := scope.Wallets().FindByID(txCtx, walletID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return fmt.Errorf("%w: wallet %s", ports.ErrNotFound, walletID)
			}
			return err
		}
		view = walletports.WalletView{
			WalletID: w.ID(),
			PlayerID: w.PlayerID(),
			Balance:  w.Balance(),
			Version:  w.Version(),
		}
		return nil
	})
	if err != nil {
		return walletports.WalletView{}, err
	}
	return view, nil
}
