package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/event"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func (s *ResolvePendingReferencesService) rearmOrExpire(
	ctx context.Context,
	scope ports.TxScope,
	pending *transaction.Transaction,
	code transaction.FailureCode,
	now time.Time,
	outcome *resolveOutcome,
) error {
	nextAttempts := pending.Attempts() + 1

	// §7: esgotado o teto, finaliza como REJECTED com REFERENCE_NOT_FOUND (e não o
	// código da última tentativa): o desfecho significa "não apareceu dentro do prazo".
	if nextAttempts > s.maxAttempts {
		return s.finalizeRejection(ctx, scope, pending, transaction.FailureReferenceNotFound, now, outcome)
	}

	nextRetryAt := now.Add(exponentialBackoff(s.baseBackoff, nextAttempts))
	// Auto-transição PENDING_REFERENCE -> PENDING_REFERENCE: rearma a espera e
	// incrementa `attempts` (ver state.go).
	if err := pending.MarkPendingReference(code, nextRetryAt, now); err != nil {
		return err
	}
	if err := scope.Transactions().Update(ctx, pending); err != nil {
		return err
	}

	correlationID, err := s.correlationFor(ctx, pending)
	if err != nil {
		return err
	}
	pendingEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	pendingEvent, err := event.NewWagerTransactionPendingReference(pendingEventID, correlationID, "", pending, now)
	if err != nil {
		return fmt.Errorf("%w: pending event: %v", ports.ErrValidation, err)
	}
	record, err := transactionEventRecord(pendingEvent.Envelope, pendingEvent)
	if err != nil {
		return err
	}
	if err := scope.Outbox().Append(ctx, record); err != nil {
		return err
	}

	*outcome = outcomeRescheduled
	return nil
}

// correlationFor devolve o correlationId da transação, gerando um novo se vazio. O
// fallback cobre linhas gravadas antes do campo existir; o envelope exige
// correlationId não vazio (§11).
