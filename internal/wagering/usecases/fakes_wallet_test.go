package usecases

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

type fakeWalletRepository struct{ store *fakeStore }

func (r *fakeWalletRepository) Insert(ctx context.Context, w *wallet.Wallet) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	// Emula UNIQUE (player_id, currency).
	for _, existing := range r.store.wallets {
		if existing.PlayerID() == w.PlayerID() && existing.Currency().Equal(w.Currency()) {
			return ports.ErrAlreadyExists
		}
	}
	if _, exists := r.store.wallets[w.ID()]; exists {
		return ports.ErrAlreadyExists
	}
	r.store.wallets[w.ID()] = w
	return nil
}

func (r *fakeWalletRepository) FindByPlayerAndCurrency(ctx context.Context, playerID wallet.PlayerID, currency money.Currency) (*wallet.Wallet, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, w := range r.store.wallets {
		if w.PlayerID() == playerID && w.Currency().Equal(currency) {
			return w, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *fakeWalletRepository) FindByID(ctx context.Context, id wallet.ID) (*wallet.Wallet, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	w, ok := r.store.wallets[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return w, nil
}

// LockByID: no fake, "travar" é apenas buscar. Ver a limitação documentada.
func (r *fakeWalletRepository) LockByID(ctx context.Context, id wallet.ID) (*wallet.Wallet, error) {
	return r.FindByID(ctx, id)
}

func (r *fakeWalletRepository) Update(ctx context.Context, w *wallet.Wallet) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if _, ok := r.store.wallets[w.ID()]; !ok {
		return ports.ErrNotFound
	}
	r.store.wallets[w.ID()] = w
	return nil
}
