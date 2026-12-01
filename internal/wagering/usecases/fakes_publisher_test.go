package usecases

import (
	"context"
	"sync"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// -----------------------------------------------------------------------------
// Publisher
// -----------------------------------------------------------------------------

// fakeEventPublisher registra as publicações e pode ser instruído a falhar.
type fakeEventPublisher struct {
	mu        sync.Mutex
	published []ports.OutboxRecord
	groupIDs  []string
	failNext  error
}

func (p *fakeEventPublisher) Publish(ctx context.Context, record ports.OutboxRecord, groupID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.failNext != nil {
		err := p.failNext
		p.failNext = nil
		return err
	}
	p.published = append(p.published, record)
	p.groupIDs = append(p.groupIDs, groupID)
	return nil
}

// count publica com sucesso quantos eventos foram entregues ao broker.
func (p *fakeEventPublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.published)
}
