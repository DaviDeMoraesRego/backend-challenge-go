// Muitas colunas de `wager_transactions` são nuláveis (OPENING sem provedor, transação
// não processada sem processed_at, REJECTED sem saldo observado): lemos NULL para
// ponteiros e convertemos com helpers (derefString etc.). UUIDs usam cast explícito
// (`$1::uuid` no INSERT, `id::text` na leitura) para não depender da inferência do pgx.
package postgres

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// transactionColumns é a projeção única de leitura (`::text` nos UUIDs).
const transactionColumns = `
	id::text, origin, kind, state,
	player_id::text, wallet_id::text, currency, amount_minor,
	provider_id, external_transaction_id, idempotency_key, payload_hash, round_id, game_id,
	reference_external_transaction_id, reference_transaction_id::text, correlation_id,
	failure_code, result_balance_minor, attempts, next_retry_at,
	created_at, updated_at, processed_at`

type wagerTransactionRepository struct {
	q database.Querier
}

var _ ports.WagerTransactionRepository = (*wagerTransactionRepository)(nil)

// Insert grava a transação já em seu estado FINAL (PROCESSED/REJECTED/PENDING_REFERENCE):
// o caso de uso aplica as transições em memória e persiste uma única vez (§6.3 permite
// concluir operações sem dependências sem commit intermediário de aceite).
func (r *wagerTransactionRepository) Insert(ctx context.Context, tx *transaction.Transaction) error {
	const query = `
		INSERT INTO wager_transactions (
			id, origin, kind, state,
			player_id, wallet_id, currency, amount_minor,
			provider_id, external_transaction_id, idempotency_key, payload_hash, round_id, game_id,
			reference_external_transaction_id, reference_transaction_id, correlation_id,
			failure_code, result_balance_minor, attempts, next_retry_at,
			created_at, updated_at, processed_at
		) VALUES (
			$1::uuid, $2, $3, $4,
			$5::uuid, $6::uuid, $7, $8,
			$9, $10, $11, $12, $13, $14,
			$15, $16::uuid, $17,
			$18, $19, $20, $21,
			$22, $23, $24
		)`

	_, err := r.q.Exec(ctx, query,
		tx.ID().String(),
		tx.Origin().String(),
		tx.Kind().String(),
		tx.State().String(),
		tx.PlayerID().String(),
		tx.WalletID().String(),
		tx.Amount().Currency().String(),
		tx.Amount().AmountMinor(),
		nullString(tx.ProviderID().String()),
		nullString(tx.ExternalTransactionID().String()),
		nullString(tx.IdempotencyKey().String()),
		nullString(tx.PayloadHash().String()),
		nullString(tx.RoundID()),
		nullString(tx.GameID()),
		nullString(tx.ReferenceExternalTransactionID().String()),
		nullUUID(tx.ReferenceTransactionID()),
		nullString(tx.CorrelationID()),
		nullString(tx.FailureCode().String()),
		nullAmount(tx.ResultBalance()),
		tx.Attempts(),
		nullTime(tx.NextRetryAt()),
		tx.CreatedAt(),
		tx.UpdatedAt(),
		nullTime(tx.ProcessedAt()),
	)
	// Violação de UNIQUE vira ports.ErrAlreadyExists: gatilho do REPLAY (§9).
	return database.MapError(err)
}

// Update persiste as transições e os campos que elas alteram. Não atualiza payload_hash
// nem metadados: a identidade da operação é imutável (mudar o hash quebraria o replay).
func (r *wagerTransactionRepository) Update(ctx context.Context, tx *transaction.Transaction) error {
	const query = `
		UPDATE wager_transactions
		   SET state = $2,
		       reference_transaction_id = $3::uuid,
		       failure_code = $4,
		       result_balance_minor = $5,
		       attempts = $6,
		       next_retry_at = $7,
		       updated_at = $8,
		       processed_at = $9
		 WHERE id = $1::uuid`

	tag, err := r.q.Exec(ctx, query,
		tx.ID().String(),
		tx.State().String(),
		nullUUID(tx.ReferenceTransactionID()),
		nullString(tx.FailureCode().String()),
		nullAmount(tx.ResultBalance()),
		tx.Attempts(),
		nullTime(tx.NextRetryAt()),
		tx.UpdatedAt(),
		nullTime(tx.ProcessedAt()),
	)
	if err != nil {
		return database.MapError(err)
	}
	return database.RequireAffectedRow(tag)
}

// FindByIDempotencyKey é a PRIMEIRA consulta do fluxo de escrita (§9).
