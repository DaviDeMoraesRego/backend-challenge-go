package usecases

import (
	"context"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

type fakeOutboxRepository struct{ store *fakeStore }

func (r *fakeOutboxRepository) Append(ctx context.Context, records ...ports.OutboxRecord) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	r.store.outbox = append(r.store.outbox, records...)
	return nil
}

func (r *fakeOutboxRepository) ClaimPending(ctx context.Context, now, leaseUntil time.Time, limit int) ([]ports.OutboxRecord, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	var claimed []ports.OutboxRecord
	for i := range r.store.outbox {
		record := &r.store.outbox[i]
		if !record.PublishedAt.IsZero() {
			continue
		}
		if _, dead := r.store.deadOutbox[record.EventID]; dead {
			continue
		}
		if record.NextAttemptAt.After(now) {
			// Reservado por outro publisher (lease ainda válido).
			continue
		}

		// Emula o LEASE do `UPDATE ... SET next_attempt_at = leaseUntil`: a linha
		// fica indisponível até o lease vencer, sem manter lock aberto.
		record.NextAttemptAt = leaseUntil
		claimed = append(claimed, *record)

		if limit > 0 && len(claimed) == limit {
			break
		}
	}
	return claimed, nil
}

func (r *fakeOutboxRepository) MarkPublished(ctx context.Context, eventID string, publishedAt time.Time) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	idx := r.store.outboxIndex(eventID)
	if idx < 0 {
		return ports.ErrNotFound
	}
	r.store.outbox[idx].PublishedAt = publishedAt
	return nil
}

func (r *fakeOutboxRepository) Reschedule(ctx context.Context, eventID string, attempts int, nextAttemptAt time.Time) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	idx := r.store.outboxIndex(eventID)
	if idx < 0 {
		return ports.ErrNotFound
	}
	r.store.outbox[idx].Attempts = attempts
	r.store.outbox[idx].NextAttemptAt = nextAttemptAt
	return nil
}

// MarkDead espelha o adapter: marca como morto e incrementa attempts.
func (r *fakeOutboxRepository) MarkDead(ctx context.Context, eventID string, deadAt time.Time) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	if r.store.deadOutbox == nil {
		r.store.deadOutbox = map[string]struct{}{}
	}
	r.store.deadOutbox[eventID] = struct{}{}
	if idx := r.store.outboxIndex(eventID); idx >= 0 {
		r.store.outbox[idx].Attempts++
	}
	return nil
}
