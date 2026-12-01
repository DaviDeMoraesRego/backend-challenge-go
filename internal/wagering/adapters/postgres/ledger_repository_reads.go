package postgres

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (r *ledgerRepository) ListByWallet(ctx context.Context, walletID wallet.ID, afterID int64, limit int) ([]*ledger.Entry, error) {
	// JOIN com wallets para trazer a moeda real: o ledger não a armazena.
	query := `SELECT ` + ledgerColumns + `
		FROM wallet_ledger_entries l
		JOIN wallets w ON w.id = l.wallet_id
		WHERE l.wallet_id = $1::uuid AND l.id > $2
		ORDER BY l.id
		LIMIT $3`

	rows, err := r.q.Query(ctx, query, walletID.String(), afterID, limit)
	if err != nil {
		return nil, database.MapError(err)
	}
	defer rows.Close()

	var entries []*ledger.Entry
	for rows.Next() {
		entry, err := scanLedgerEntry(rows)
		if err != nil {
			return nil, err
		}
		entries = append(entries, entry)
	}
	if err := rows.Err(); err != nil {
		return nil, database.MapError(err)
	}
	return entries, nil
}

// SumSignedAmounts reconstrói o saldo (§9) como SUM(CREDIT) - SUM(DEBIT). O JOIN com
// `wallets` traz a moeda da própria carteira (o saldo reconstruído precisa dela para
// virar Money, sem parâmetro extra sujeito a erro). COALESCE cobre a carteira sem
// lançamentos (soma de nada é zero, não NULL).
func (r *ledgerRepository) SumSignedAmounts(ctx context.Context, walletID wallet.ID) (money.Money, error) {
	const query = `
		SELECT
			COALESCE(SUM(CASE WHEN l.direction = 'CREDIT' THEN l.amount_minor ELSE -l.amount_minor END), 0),
			w.currency
		  FROM wallets w
		  LEFT JOIN wallet_ledger_entries l ON l.wallet_id = w.id
		 WHERE w.id = $1::uuid
		 GROUP BY w.currency`

	var (
		totalMinor int64
		currency   string
	)
	if err := r.q.QueryRow(ctx, query, walletID.String()).Scan(&totalMinor, &currency); err != nil {
		return money.Money{}, database.MapError(err)
	}

	return money.New(totalMinor, money.Currency(currency))
}

// CountByWallet devolve `checkedEntries` da reconciliação (§9).
func (r *ledgerRepository) CountByWallet(ctx context.Context, walletID wallet.ID) (int, error) {
	const query = `SELECT COUNT(*) FROM wallet_ledger_entries WHERE wallet_id = $1::uuid`

	var count int
	if err := r.q.QueryRow(ctx, query, walletID.String()).Scan(&count); err != nil {
		return 0, database.MapError(err)
	}
	return count, nil
}

// scanLedgerEntry reconstrói o lançamento, revalidando a cadeia de saldo.
