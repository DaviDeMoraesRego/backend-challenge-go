package postgres

import (
	"context"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
)

func (r *wagerTransactionRepository) FindByIDempotencyKey(ctx context.Context, key transaction.IdempotencyKey) (*transaction.Transaction, error) {
	query := `SELECT ` + transactionColumns + ` FROM wager_transactions WHERE idempotency_key = $1`
	return r.findOne(ctx, query, key.String())
}

// FindByProviderAndExternalID resolve a chave natural externa (§9/§7).
func (r *wagerTransactionRepository) FindByProviderAndExternalID(ctx context.Context, providerID transaction.ProviderID, externalID transaction.ExternalTransactionID) (*transaction.Transaction, error) {
	query := `SELECT ` + transactionColumns + `
		FROM wager_transactions
		WHERE origin = 'EXTERNAL' AND provider_id = $1 AND external_transaction_id = $2`
	return r.findOne(ctx, query, providerID.String(), externalID.String())
}

// FindByID busca pela identidade interna.
func (r *wagerTransactionRepository) FindByID(ctx context.Context, id transaction.ID) (*transaction.Transaction, error) {
	query := `SELECT ` + transactionColumns + ` FROM wager_transactions WHERE id = $1::uuid`
	return r.findOne(ctx, query, id.String())
}

// HasSuccessfulReversal responde se a referência já recebeu uma reversão confirmada
// (§7). EXISTS para na primeira linha. A garantia contra duplo estorno é o índice único
// parcial do schema (wtx_reversal_once_per_reference_uniq); esta consulta só permite
// devolver um failureCode claro em vez de uma violação de constraint crua.
func (r *wagerTransactionRepository) HasSuccessfulReversal(ctx context.Context, providerID transaction.ProviderID, referenceExternalID transaction.ExternalTransactionID) (bool, error) {
	const query = `
		SELECT EXISTS (
			SELECT 1
			  FROM wager_transactions
			 WHERE kind IN ('REFUND', 'ROLLBACK')
			   AND state = 'PROCESSED'
			   AND provider_id = $1
			   AND reference_external_transaction_id = $2
		)`

	var exists bool
	if err := r.q.QueryRow(ctx, query, providerID.String(), referenceExternalID.String()).Scan(&exists); err != nil {
		return false, database.MapError(err)
	}
	return exists, nil
}

// ListDuePendingReferences devolve as pendências vencidas, ordenadas por next_retry_at
// (mais antigas primeiro — comportamento reproduzível).
//
// Não usa SKIP LOCKED de propósito: o lock duraria só a leitura, não a aplicação da
// reversão (que ocorre na transação seguinte, sobre a carteira). A coordenação real é
// o lock da carteira com releitura do estado; SKIP LOCKED daria falsa exclusividade.
func (r *wagerTransactionRepository) ListDuePendingReferences(ctx context.Context, now time.Time, limit int) ([]*transaction.Transaction, error) {
	query := `SELECT ` + transactionColumns + `
		FROM wager_transactions
		WHERE state = 'PENDING_REFERENCE' AND next_retry_at <= $1
		ORDER BY next_retry_at, id
		LIMIT $2`

	rows, err := r.q.Query(ctx, query, now, limit)
	if err != nil {
		return nil, database.MapError(err)
	}
	// defer rows.Close() cobre o caminho de erro no meio do laço (o pgx fecha ao esgotar).
	defer rows.Close()

	var due []*transaction.Transaction
	for rows.Next() {
		tx, err := scanTransaction(rows)
		if err != nil {
			return nil, err
		}
		due = append(due, tx)
	}
	// rows.Err() captura falhas de comunicação que interromperam a leitura antes do fim.
	if err := rows.Err(); err != nil {
		return nil, database.MapError(err)
	}
	return due, nil
}

func (r *wagerTransactionRepository) findOne(ctx context.Context, query string, args ...any) (*transaction.Transaction, error) {
	return scanTransaction(r.q.QueryRow(ctx, query, args...))
}

// transactionRow espelha as colunas, com ponteiros para as nuláveis.
