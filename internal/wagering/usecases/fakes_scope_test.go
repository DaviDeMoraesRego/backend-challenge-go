package usecases

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

type fakeTxScope struct{ store *fakeStore }

func (s *fakeTxScope) Wallets() walletports.WalletRepository {
	return &fakeWalletRepository{store: s.store}
}
func (s *fakeTxScope) Transactions() ports.WagerTransactionRepository {
	return &fakeTransactionRepository{store: s.store}
}
func (s *fakeTxScope) Ledger() ports.LedgerRepository { return &fakeLedgerRepository{store: s.store} }
func (s *fakeTxScope) Inbox() ports.InboxRepository   { return &fakeInboxRepository{store: s.store} }
func (s *fakeTxScope) Outbox() ports.OutboxRepository { return &fakeOutboxRepository{store: s.store} }

// fakeUnitOfWork executa o bloco e devolve o erro (sem rollback — ver o cabeçalho).
type fakeUnitOfWork struct{ store *fakeStore }

func (u *fakeUnitOfWork) Execute(ctx context.Context, fn func(context.Context, ports.TxScope) error) error {
	return fn(ctx, &fakeTxScope{store: u.store})
}
