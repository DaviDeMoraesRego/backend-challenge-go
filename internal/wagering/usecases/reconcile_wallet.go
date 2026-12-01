package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

var _ walletports.ReconcileWallet = (*ReconcileWalletService)(nil)

// ReconcileWalletService implementa POST /wallets/:walletId/reconciliation (§9).
type ReconcileWalletService struct {
	uow ports.UnitOfWork
}

func NewReconcileWalletService(uow ports.UnitOfWork) *ReconcileWalletService {
	return &ReconcileWalletService{uow: uow}
}

// Execute confronta o saldo armazenado com o reconstruído do ledger (§9). Saldo, soma
// dos lançamentos e contagem são lidos na MESMA transação: ler em transações distintas
// poderia capturar o saldo após um commit e o ledger antes dele, gerando divergência
// FALSA. A reconciliação nunca altera o saldo — a correção é um NOVO lançamento (§5.5).
func (s *ReconcileWalletService) Execute(ctx context.Context, query walletports.ReconcileWalletQuery) (walletports.ReconcileWalletResult, error) {
	if err := requireInternal(query.Principal, "wallet reconciliation"); err != nil {
		return walletports.ReconcileWalletResult{}, err
	}
	walletID, err := walletIDFromString(query.WalletID)
	if err != nil {
		return walletports.ReconcileWalletResult{}, err
	}

	var result walletports.ReconcileWalletResult
	err = s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		w, err := scope.Wallets().FindByID(txCtx, walletID)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return fmt.Errorf("%w: wallet %s", ports.ErrNotFound, walletID)
			}
			return err
		}

		calculated, err := scope.Ledger().SumSignedAmounts(txCtx, walletID)
		if err != nil {
			return err
		}
		checked, err := scope.Ledger().CountByWallet(txCtx, walletID)
		if err != nil {
			return err
		}

		stored := w.Balance()
		// `difference` = armazenado - reconstruído, exatamente como o §9 define.
		difference, err := stored.Sub(calculated)
		if err != nil {
			return fmt.Errorf("reconciliation: cannot compute difference: %w", err)
		}

		result = walletports.ReconcileWalletResult{
			WalletID:          w.ID(),
			StoredBalance:     stored,
			CalculatedBalance: calculated,
			Difference:        difference,
			Consistent:        difference.IsZero(),
			CheckedEntries:    checked,
		}
		return nil
	})
	if err != nil {
		return walletports.ReconcileWalletResult{}, err
	}
	return result, nil
}

// transactionView projeta o agregado acessor por acessor (não quebra o encapsulamento).
