// Ledger append-only (§5.5): não existe Update/Delete por design — correções exigem
// NOVOS lançamentos, e o banco recusa mutação por TRIGGER. A soma da reconciliação
// resolve a moeda com um JOIN na carteira.
package postgres

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// O ledger guarda só BIGINT em unidades mínimas; a moeda vem da carteira via JOIN.
const ledgerColumns = `
	l.id, l.wallet_id::text, l.transaction_id::text, l.direction,
	l.amount_minor, l.balance_before_minor, l.balance_after_minor, l.created_at,
	w.currency`

type ledgerRepository struct {
	q database.Querier
}

var _ ports.LedgerRepository = (*ledgerRepository)(nil)

// Append insere um lançamento. O id é atribuído pelo BIGSERIAL e não é devolvido (o
// agregado em memória segue com id zero; quem lê depois recebe ids reais do banco).
func (r *ledgerRepository) Append(ctx context.Context, entry *ledger.Entry) error {
	const query = `
		INSERT INTO wallet_ledger_entries (
			wallet_id, transaction_id, direction,
			amount_minor, balance_before_minor, balance_after_minor, created_at
		) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, $7)`

	_, err := r.q.Exec(ctx, query,
		entry.WalletID().String(),
		entry.TransactionID().String(),
		entry.Direction().String(),
		entry.Amount().AmountMinor(),
		entry.BalanceBefore().AmountMinor(),
		entry.BalanceAfter().AmountMinor(),
		entry.CreatedAt(),
	)
	if err == nil {
		return nil
	}
	// UNIQUE (wallet_id, transaction_id) violado: o mesmo lançamento entrou duas vezes
	// — backstop contra movimentação duplicada (§5.7).
	return database.MapError(err)
}

// ListByWallet devolve uma página por `id` crescente. `id > afterID` é o coração da
// paginação por cursor (§9): range scan direto no índice (wallet_id, id).
