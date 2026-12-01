package usecases

import (
	"context"
	"sort"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

type fakeTransactionRepository struct{ store *fakeStore }

func (r *fakeTransactionRepository) Insert(ctx context.Context, tx *transaction.Transaction) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, existing := range r.store.transactions {
		// UNIQUE (idempotency_key).
		if tx.IdempotencyKey() != "" && existing.IdempotencyKey() == tx.IdempotencyKey() {
			return ports.ErrAlreadyExists
		}
		// UNIQUE (provider_id, external_transaction_id) para origem EXTERNAL.
		if tx.Origin() == transaction.OriginExternal && existing.Origin() == transaction.OriginExternal &&
			existing.ProviderID() == tx.ProviderID() &&
			existing.ExternalTransactionID() == tx.ExternalTransactionID() {
			return ports.ErrAlreadyExists
		}
		// UNIQUE (wallet_id) WHERE kind = 'OPENING' — um crédito inicial por carteira.
		if tx.Kind() == transaction.KindOpening && existing.Kind() == transaction.KindOpening &&
			existing.WalletID() == tx.WalletID() {
			return ports.ErrAlreadyExists
		}
	}
	if _, exists := r.store.transactions[tx.ID()]; exists {
		return ports.ErrAlreadyExists
	}
	r.store.transactions[tx.ID()] = tx
	return nil
}

func (r *fakeTransactionRepository) Update(ctx context.Context, tx *transaction.Transaction) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if _, ok := r.store.transactions[tx.ID()]; !ok {
		return ports.ErrNotFound
	}
	r.store.transactions[tx.ID()] = tx
	return nil
}

func (r *fakeTransactionRepository) FindByIDempotencyKey(ctx context.Context, key transaction.IdempotencyKey) (*transaction.Transaction, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, tx := range r.store.transactions {
		if tx.IdempotencyKey() == key {
			return tx, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *fakeTransactionRepository) FindByProviderAndExternalID(ctx context.Context, providerID transaction.ProviderID, externalID transaction.ExternalTransactionID) (*transaction.Transaction, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, tx := range r.store.transactions {
		if tx.Origin() == transaction.OriginExternal &&
			tx.ProviderID() == providerID &&
			tx.ExternalTransactionID() == externalID {
			return tx, nil
		}
	}
	return nil, ports.ErrNotFound
}

func (r *fakeTransactionRepository) FindByID(ctx context.Context, id transaction.ID) (*transaction.Transaction, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	tx, ok := r.store.transactions[id]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return tx, nil
}

// HasSuccessfulReversal emula o índice único parcial wtx_reversal_once_per_reference_uniq.
func (r *fakeTransactionRepository) HasSuccessfulReversal(ctx context.Context, providerID transaction.ProviderID, referenceExternalID transaction.ExternalTransactionID) (bool, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	for _, tx := range r.store.transactions {
		if tx.Kind().IsReversal() &&
			tx.State() == transaction.StateProcessed &&
			tx.ProviderID() == providerID &&
			tx.ReferenceExternalTransactionID() == referenceExternalID {
			return true, nil
		}
	}
	return false, nil
}

// ListDuePendingReferences devolve as pendências vencidas, ordenadas: a iteração de
// mapa em Go é aleatória e sem ordenar o teste ficaria intermitente.
func (r *fakeTransactionRepository) ListDuePendingReferences(ctx context.Context, now time.Time, limit int) ([]*transaction.Transaction, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var due []*transaction.Transaction
	for _, tx := range r.store.transactions {
		if tx.State() == transaction.StatePendingReference && !tx.NextRetryAt().After(now) {
			due = append(due, tx)
		}
	}
	sort.Slice(due, func(i, j int) bool {
		if due[i].NextRetryAt().Equal(due[j].NextRetryAt()) {
			return due[i].ID() < due[j].ID()
		}
		return due[i].NextRetryAt().Before(due[j].NextRetryAt())
	})
	if limit > 0 && len(due) > limit {
		due = due[:limit]
	}
	return due, nil
}
