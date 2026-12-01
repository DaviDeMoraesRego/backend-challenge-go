package usecases

import (
	"context"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

type fakeInboxRepository struct{ store *fakeStore }

func (r *fakeInboxRepository) Register(ctx context.Context, consumerName, messageID, messageHash string) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	key := inboxKey(consumerName, messageID)
	if _, exists := r.store.inbox[key]; exists {
		return ports.ErrAlreadyExists
	}
	r.store.inbox[key] = &ports.InboxMessage{
		ConsumerName: consumerName,
		MessageID:    messageID,
		MessageHash:  messageHash,
		ReceivedAt:   time.Now().UTC(),
	}
	return nil
}

func (r *fakeInboxRepository) MarkProcessed(ctx context.Context, consumerName, messageID string) error {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	record, ok := r.store.inbox[inboxKey(consumerName, messageID)]
	if !ok {
		return ports.ErrNotFound
	}
	record.ProcessedAt = time.Now().UTC()
	return nil
}

func (r *fakeInboxRepository) Find(ctx context.Context, consumerName, messageID string) (*ports.InboxMessage, error) {
	r.store.mu.Lock()
	defer r.store.mu.Unlock()

	record, ok := r.store.inbox[inboxKey(consumerName, messageID)]
	if !ok {
		return nil, ports.ErrNotFound
	}
	return record, nil
}
