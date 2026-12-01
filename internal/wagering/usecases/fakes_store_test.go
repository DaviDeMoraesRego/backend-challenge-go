// Fakes in-memory das portas outbound para testar as regras aplicacionais sem banco.
// Emulam as constraints de unicidade (-> ErrAlreadyExists) e a ausência de registro
// (-> ErrNotFound), além do "bigserial" do ledger. NÃO emulam transação de verdade (sem
// rollback) nem locks: atomicidade e concorrência reais são provadas contra o Postgres
// nos testes de integração.
package usecases

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// fakeClock devolve sempre o mesmo instante até ser avançado (determinismo para
// backoff, TTL e timestamps).
type fakeClock struct{ now time.Time }

func (c *fakeClock) Now() time.Time { return c.now }

func (c *fakeClock) advance(d time.Duration) { c.now = c.now.Add(d) }

// fakeIDs gera identificadores sequenciais e legíveis ("tx-0001"); o domínio exige
// apenas não-vazio.
type fakeIDs struct {
	mu     sync.Mutex
	prefix string
	seq    int
}

func (g *fakeIDs) NewID(context.Context) (string, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.seq++
	return fmt.Sprintf("%s-%04d", g.prefix, g.seq), nil
}

type fakeStore struct {
	mu sync.Mutex

	wallets      map[wallet.ID]*wallet.Wallet
	transactions map[transaction.ID]*transaction.Transaction
	ledger       []*ledger.Entry
	ledgerNextID int64

	inbox  map[string]*ports.InboxMessage
	outbox []ports.OutboxRecord

	// deadOutbox emula outbox_events.dead_at: eventos desistidos saem do ClaimPending.
	deadOutbox map[string]struct{}
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		wallets:      map[wallet.ID]*wallet.Wallet{},
		transactions: map[transaction.ID]*transaction.Transaction{},
		inbox:        map[string]*ports.InboxMessage{},
		deadOutbox:   map[string]struct{}{},
	}
}

// outboxByEventID encontra o índice de um evento na outbox.
func (s *fakeStore) outboxIndex(eventID string) int {
	for i := range s.outbox {
		if s.outbox[i].EventID == eventID {
			return i
		}
	}
	return -1
}

// inboxKey monta a chave composta (consumerName, messageId) — a mesma da PK.
func inboxKey(consumerName, messageID string) string {
	return consumerName + "|" + messageID
}
