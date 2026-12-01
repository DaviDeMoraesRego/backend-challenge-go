package postgres

import (
	"context"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
)

func (r *outboxRepository) MarkPublished(ctx context.Context, eventID string, publishedAt time.Time) error {
	const query = `
		UPDATE outbox_events
		   SET published_at = $2
		 WHERE id = $1::uuid`

	tag, err := r.q.Exec(ctx, query, eventID, publishedAt)
	if err != nil {
		return database.MapError(err)
	}
	return database.RequireAffectedRow(tag)
}

// Reschedule reagenda um evento que falhou, registrando a tentativa.
func (r *outboxRepository) Reschedule(ctx context.Context, eventID string, attempts int, nextAttemptAt time.Time) error {
	const query = `
		UPDATE outbox_events
		   SET attempts = $2, next_attempt_at = $3
		 WHERE id = $1::uuid`

	tag, err := r.q.Exec(ctx, query, eventID, attempts, nextAttemptAt)
	if err != nil {
		return database.MapError(err)
	}
	return database.RequireAffectedRow(tag)
}

// MarkDead retira do polling um evento que atingiu o teto de tentativas, sem apagar
// a linha (auditoria). Só age sobre eventos ainda não publicados.
func (r *outboxRepository) MarkDead(ctx context.Context, eventID string, deadAt time.Time) error {
	const query = `
		UPDATE outbox_events
		   SET dead_at = $2, next_attempt_at = $2, attempts = attempts + 1
		 WHERE id = $1::uuid AND published_at IS NULL`

	if _, err := r.q.Exec(ctx, query, eventID, deadAt); err != nil {
		return database.MapError(err)
	}
	return nil // evento já publicado: no-op
}

// batchBuilder acumula comandos e os envia em sequência. Existe porque os
// repositórios dependem de `querier`, que não inclui SendBatch — mantendo-os
// agnósticos entre pool e transação.
