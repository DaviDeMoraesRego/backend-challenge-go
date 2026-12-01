package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var _ ports.GetWagerTransactionByExternalID = (*GetWagerTransactionByExternalIDService)(nil)

// GetWagerTransactionByExternalIDService implementa
// GET /providers/:providerId/wagering/transactions/:externalTransactionId (§9).
type GetWagerTransactionByExternalIDService struct {
	uow ports.UnitOfWork
}

func NewGetWagerTransactionByExternalIDService(uow ports.UnitOfWork) *GetWagerTransactionByExternalIDService {
	return &GetWagerTransactionByExternalIDService{uow: uow}
}

// Execute busca a transação pelo par (providerId, externalTransactionId). O providerId
// vem da rota, mas para um provedor é validado contra a identidade do token (§2: a URL
// nunca é fonte de autoridade); trocar o id na URL resulta em 403.
func (s *GetWagerTransactionByExternalIDService) Execute(ctx context.Context, query ports.GetTransactionByExternalIDQuery) (ports.TransactionView, error) {
	providerID, err := providerIDFromString(query.ProviderID)
	if err != nil {
		return ports.TransactionView{}, err
	}
	externalID, err := externalTransactionIDFromString(query.ExternalTransactionID)
	if err != nil {
		return ports.TransactionView{}, err
	}

	if query.Principal.IsProvider() && query.Principal.ProviderID != providerID.String() {
		return ports.TransactionView{}, fmt.Errorf(
			"%w: identity %q cannot read transactions of provider %q",
			ports.ErrForbidden, query.Principal.ProviderID, providerID)
	}
	if !query.Principal.IsProvider() && !query.Principal.IsInternal() {
		return ports.TransactionView{}, fmt.Errorf("%w: unknown scope %q",
			ports.ErrForbidden, query.Principal.Scope)
	}

	var view ports.TransactionView
	err = s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		tx, err := scope.Transactions().FindByProviderAndExternalID(txCtx, providerID, externalID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return fmt.Errorf("%w: transaction %s/%s", ports.ErrNotFound, providerID, externalID)
			}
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

// authorizeTransactionAccess aplica a regra de isolamento entre provedores (§2).
