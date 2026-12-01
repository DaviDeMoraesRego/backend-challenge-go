package postgres

import (
	"context"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

type outboxRepository struct {
	q database.Querier
}

var _ ports.OutboxRepository = (*outboxRepository)(nil)

// Append grava os eventos. Como já estamos dentro de uma transação aberta, o ganho é
// de latência (round trips); a atomicidade vem da transação do chamador. Um erro em
// qualquer INSERT aborta a transação inteira — evento faltando seria pior que operação desfeita.
func (r *outboxRepository) Append(ctx context.Context, records ...ports.OutboxRecord) error {
	if len(records) == 0 {
		return nil
	}

	const query = `
		INSERT INTO outbox_events (
			id, aggregate_type, aggregate_id, event_type, event_version,
			payload, correlation_id, causation_id, occurred_at,
			attempts, next_attempt_at
		) VALUES ($1::uuid, $2, $3::uuid, $4, $5, $6, $7, $8, $9, $10, $11)`

	batch := &batchBuilder{q: r.q}
	for _, record := range records {
		batch.add(ctx, query,
			record.EventID,
			record.AggregateType,
			record.AggregateID,
			record.EventType,
			record.EventVersion,
			record.Payload, // []byte -> jsonb
			nullString(record.CorrelationID),
			nullString(record.CausationID),
			record.OccurredAt,
			record.Attempts,
			record.NextAttemptAt,
		)
	}
	return batch.flush(ctx)
}

// ClaimPending reserva um lote pendente (vencido, mais atrasado primeiro) e aplica o
// LEASE:
//
//	SELECT id FROM outbox_events
//	 WHERE published_at IS NULL AND next_attempt_at <= $1
//	 ORDER BY next_attempt_at LIMIT $2 FOR UPDATE SKIP LOCKED
//	-- UPDATE ... SET next_attempt_at = leaseUntil ... RETURNING ...
//
// FOR UPDATE SKIP LOCKED faz o publisher PULAR linhas já bloqueadas por outro, sem
// esperar — é o que permite múltiplos publishers disputarem a mesma tabela (§11). Em
// vez de MANTER o lock durante a publicação (prenderia a linha pelo tempo de rede),
// empurramos next_attempt_at para leaseUntil e cometemos: a linha fica "reservada por
// tempo" e, se o processo morrer, o lease vence e outra instância assume (§11).
func (r *outboxRepository) ClaimPending(ctx context.Context, now, leaseUntil time.Time, limit int) ([]ports.OutboxRecord, error) {
	const query = `
		WITH claimed AS (
			SELECT id
			  FROM outbox_events
			 WHERE published_at IS NULL
			   AND dead_at IS NULL
			   AND next_attempt_at <= $1
			 ORDER BY next_attempt_at
			 LIMIT $2
			 FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox_events AS o
		   SET next_attempt_at = $3
		  FROM claimed
		 WHERE o.id = claimed.id
		RETURNING
			o.id::text, o.aggregate_type, o.aggregate_id::text, o.event_type, o.event_version,
			o.payload, o.correlation_id, o.causation_id, o.occurred_at,
			o.attempts, o.next_attempt_at, o.published_at`

	rows, err := r.q.Query(ctx, query, now, limit, leaseUntil)
	if err != nil {
		return nil, database.MapError(err)
	}
	defer rows.Close()

	var records []ports.OutboxRecord
	for rows.Next() {
		var (
			record        ports.OutboxRecord
			correlationID *string
			causationID   *string
			publishedAt   *time.Time
			nextAttemptAt time.Time
		)
		if err := rows.Scan(
			&record.EventID, &record.AggregateType, &record.AggregateID,
			&record.EventType, &record.EventVersion, &record.Payload,
			&correlationID, &causationID, &record.OccurredAt,
			&record.Attempts, &nextAttemptAt, &publishedAt,
		); err != nil {
			return nil, database.MapError(err)
		}
		record.CorrelationID = derefString(correlationID)
		record.CausationID = derefString(causationID)
		record.NextAttemptAt = nextAttemptAt
		record.PublishedAt = derefTime(publishedAt)
		records = append(records, record)
	}
	if err := rows.Err(); err != nil {
		return nil, database.MapError(err)
	}
	return records, nil
}

// MarkPublished confirma a publicação, chamado DEPOIS de o broker aceitar (§5.4). A
// janela entre publicar e confirmar é aceita: se o processo morrer aí, o evento é
// republicado com o MESMO event_id (§11) e o consumidor deduplica.
