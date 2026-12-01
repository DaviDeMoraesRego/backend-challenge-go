package ports

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// WalletRepository é o acesso ao agregado Wallet.
type WalletRepository interface {
	// Insert cria a carteira e sua versão inicial.
	Insert(ctx context.Context, w *wallet.Wallet) error

	// FindByPlayerAndCurrency localiza a carteira pelo par natural (§6.2).
	// Devolve ErrNotFound se não existir.
	FindByPlayerAndCurrency(ctx context.Context, playerID wallet.PlayerID, currency money.Currency) (*wallet.Wallet, error)

	// FindByID localiza a carteira por identidade, sem lock.
	FindByID(ctx context.Context, id wallet.ID) (*wallet.Wallet, error)

	// LockByID aplica `SELECT ... FOR UPDATE` na linha: estratégia de concorrência por
	// carteira do §8 (nunca global, §5.6), serializando escritas entre processos.
	LockByID(ctx context.Context, id wallet.ID) (*wallet.Wallet, error)

	// Update persiste saldo, versão e `updatedAt`.
	Update(ctx context.Context, w *wallet.Wallet) error
}
