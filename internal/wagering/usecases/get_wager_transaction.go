package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var _ ports.GetWagerTransaction = (*GetWagerTransactionService)(nil)

// GetWagerTransactionService implementa GET /wagering/transactions/:id (§9).
type GetWagerTransactionService struct {
	uow ports.UnitOfWork
}

func NewGetWagerTransactionService(uow ports.UnitOfWork) *GetWagerTransactionService {
	return &GetWagerTransactionService{uow: uow}
}

// Execute busca a transação pelo id interno. Autorização (§2): o serviço interno vê
// qualquer transação; o provedor só vê as próprias. A checagem vem depois da leitura
// (é o dado lido que determina a posse); acesso indevido é 403 sem dado do outro.
func (s *GetWagerTransactionService) Execute(ctx context.Context, query ports.GetTransactionQuery) (ports.TransactionView, error) {
	transactionID, err := transactionIDFromString(query.TransactionID)
	if err != nil {
		return ports.TransactionView{}, err
	}

	var view ports.TransactionView
	err = s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		tx, err := scope.Transactions().FindByID(txCtx, transactionID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return fmt.Errorf("%w: transaction %s", ports.ErrNotFound, transactionID)
			}
			return err
		}
		if err := authorizeTransactionAccess(query.Principal, tx.ProviderID()); err != nil {
			return err
		}
		view = transactionView(tx)
		return nil
	})
	if err != nil {
		return ports.TransactionView{}, err
	}
	return view, nil
}
