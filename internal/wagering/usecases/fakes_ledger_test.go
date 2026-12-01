package usecases

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

type fakeLedgerRepository struct{ store *fakeStore }

// Append atribui o id sequencial aqui (como o BIGSERIAL), via ledger.Rehydrate.
func (r *fakeLedgerRepository) Append(ctx context.Context, entry *ledger.Entry) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, existing := range r.store.ledger {
		// UNIQUE (wallet_id, transaction_id).
		if existing.WalletID() == entry.WalletID() && existing.TransactionID() == entry.TransactionID() {
			return ports.ErrAlreadyExists
		}
	}

	r.store.ledgerNextID++
	stored, err := ledger.Rehydrate(ledger.RehydrateParams{
		ID:            r.store.ledgerNextID,
		WalletID:      entry.WalletID(),
		TransactionID: entry.TransactionID(),
		Direction:     entry.Direction(),
		Amount:        entry.Amount(),
		BalanceBefore: entry.BalanceBefore(),
		BalanceAfter:  entry.BalanceAfter(),
		CreatedAt:     entry.CreatedAt(),
	})
	if err != nil {
		return err
	}
	r.store.ledger = append(r.store.ledger, stored)
	return nil
}

func (r *fakeLedgerRepository) ListByWallet(ctx context.Context, walletID wallet.ID, afterID int64, limit int) ([]*ledger.Entry, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var page []*ledger.Entry
	for _, entry := range r.store.ledger {
		if entry.WalletID() == walletID && entry.ID() > afterID {
			page = append(page, entry)
		}
	}
	// O fake mantém a ordem de inserção, que é a mesma de `id` crescente — a
	// mesma garantia que o adapter Postgres dará com ORDER BY id.
	if limit > 0 && len(page) > limit {
		page = page[:limit]
	}
	return page, nil
}

func (r *fakeLedgerRepository) SumSignedAmounts(ctx context.Context, walletID wallet.ID) (money.Money, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	// Precisamos da moeda para começar a soma. Se não houver lançamento, a moeda
	// é desconhecida: devolvemos o zero da moeda da carteira correspondente.
	currency := money.Currency("")
	for _, w := range r.store.wallets {
		if w.ID() == walletID {
			currency = w.Currency()
			break
		}
	}
	if currency == "" {
		return money.Money{}, ports.ErrNotFound
	}

	total, err := money.Zero(currency)
	if err != nil {
		return money.Money{}, err
	}
	for _, entry := range r.store.ledger {
		if entry.WalletID() != walletID {
			continue
		}
		signed, err := entry.SignedAmount()
		if err != nil {
			return money.Money{}, err
		}
		total, err = total.Add(signed)
		if err != nil {
			return money.Money{}, err
		}
	}
	return total, nil
}

func (r *fakeLedgerRepository) CountByWallet(ctx context.Context, walletID wallet.ID) (int, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	count := 0
	for _, entry := range r.store.ledger {
		if entry.WalletID() == walletID {
			count++
		}
	}
	return count, nil
}
