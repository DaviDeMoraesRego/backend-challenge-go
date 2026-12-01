package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var _ ports.ResolvePendingReferences = (*ResolvePendingReferencesService)(nil)

// resolveOutcome é o desfecho do tratamento de uma pendência (tipo próprio para o
// compilador cobrir o switch de agregação).
type resolveOutcome int

const (
	// outcomeSkipped: já tratada por outra instância ou fora do estado de espera
	// (valor zero, default seguro).
	outcomeSkipped     resolveOutcome = iota
	outcomeResolved                   // referência chegou, reversão aplicada
	outcomeRescheduled                // referência indisponível, reagendada
	outcomeRejected                   // finalizada como REJECTED
)

// ResolvePendingReferencesConfig reúne a política do worker.
type ResolvePendingReferencesConfig struct {
	// BatchSize limita quantas pendências uma rodada pega de uma vez.
	BatchSize int
	// BaseBackoff é a base do backoff exponencial entre tentativas.
	BaseBackoff time.Duration
	// MaxAttempts é o teto de tentativas antes de REJEITAR (§7: "Defina um número
	// máximo de tentativas ou TTL").
	MaxAttempts int
}

// comDefaults preenche a política ausente com valores seguros.
func (c ResolvePendingReferencesConfig) comDefaults() ResolvePendingReferencesConfig {
	if c.BatchSize <= 0 {
		c.BatchSize = 50
	}
	if c.BaseBackoff <= 0 {
		c.BaseBackoff = 2 * time.Second
	}
	if c.MaxAttempts <= 0 {
		c.MaxAttempts = 8
	}
	return c
}

type ResolvePendingReferencesService struct {
	uow         ports.UnitOfWork
	clock       ports.Clock
	ids         ports.IDGenerator
	batchSize   int
	baseBackoff time.Duration
	maxAttempts int
}

func NewResolvePendingReferencesService(
	uow ports.UnitOfWork,
	clock ports.Clock,
	ids ports.IDGenerator,
	cfg ResolvePendingReferencesConfig,
) *ResolvePendingReferencesService {
	resolved := cfg.comDefaults()
	return &ResolvePendingReferencesService{
		uow:         uow,
		clock:       clock,
		ids:         ids,
		batchSize:   resolved.BatchSize,
		baseBackoff: resolved.BaseBackoff,
		maxAttempts: resolved.MaxAttempts,
	}
}

// Execute roda uma rodada. Falha isolada por pendência: uma operação com erro não
// aborta as demais (evita "registro envenenado" travando o worker — princípio da DLQ).
func (s *ResolvePendingReferencesService) Execute(ctx context.Context) (ports.ResolvePendingReferencesResult, error) {
	now := s.clock.Now()

	var due []*transaction.Transaction
	err := s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		list, err := scope.Transactions().ListDuePendingReferences(txCtx, now, s.batchSize)
		if err != nil {
			return err
		}
		due = list
		return nil
	})
	if err != nil {
		return ports.ResolvePendingReferencesResult{}, fmt.Errorf("%w: listing pending references: %v", ports.ErrUnavailable, err)
	}

	result := ports.ResolvePendingReferencesResult{Scanned: len(due)}

	for _, pending := range due {
		outcome, err := s.resolveOne(ctx, pending.ID(), now)
		if err != nil {
			result.Failed++
			continue
		}
		switch outcome {
		case outcomeResolved:
			result.Resolved++
		case outcomeRescheduled:
			result.Rescheduled++
		case outcomeRejected:
			result.Rejected++
		case outcomeSkipped:
			// Nada a somar: não é falha nem sucesso.
		}
	}

	return result, nil
}

// resolveOne trata UMA pendência dentro da sua própria transação.
func (s *ResolvePendingReferencesService) correlationFor(ctx context.Context, tx *transaction.Transaction) (string, error) {
	if tx.CorrelationID() != "" {
		return tx.CorrelationID(), nil
	}
	generated, err := s.ids.NewID(ctx)
	if err != nil {
		return "", fmt.Errorf("%w: correlation id", ports.ErrUnavailable)
	}
	return generated, nil
}
