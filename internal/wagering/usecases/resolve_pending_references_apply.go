package usecases

import (
	"context"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/event"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (s *ResolvePendingReferencesService) completeResolved(
	ctx context.Context,
	scope ports.TxScope,
	w *wallet.Wallet,
	pending *transaction.Transaction,
	reference *transaction.Transaction,
	movement wallet.Movement,
	now time.Time,
	outcome *resolveOutcome,
) error {
	// A referência interna resolvida é persistida (§6.3) antes da transição.
	if err := pending.AttachResolvedReference(reference.ID(), now); err != nil {
		return err
	}
	// PENDING_REFERENCE -> PROCESSED é transição válida na máquina de estados.
	if err := pending.MarkProcessed(movement.BalanceAfter(), now); err != nil {
		return err
	}

	entry, err := ledger.NewEntryFromMovement(pending.WalletID(), pending.ID(), movement, now)
	if err != nil {
		return fmt.Errorf("%w: ledger entry: %v", ports.ErrValidation, err)
	}

	correlationID, err := s.correlationFor(ctx, pending)
	if err != nil {
		return err
	}

	processedEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	processed, err := event.NewWagerTransactionProcessed(processedEventID, correlationID, "", pending, movement.BalanceAfter(), now)
	if err != nil {
		return fmt.Errorf("%w: processed event: %v", ports.ErrValidation, err)
	}

	balanceEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	balanceChanged, err := event.NewWalletBalanceChanged(
		balanceEventID, correlationID, processed.Envelope.EventID, w.ID(), pending.ID(), movement, now)
	if err != nil {
		return fmt.Errorf("%w: balance event: %v", ports.ErrValidation, err)
	}

	if err := scope.Wallets().Update(ctx, w); err != nil {
		return err
	}
	if err := scope.Ledger().Append(ctx, entry); err != nil {
		return err
	}
	if err := scope.Transactions().Update(ctx, pending); err != nil {
		return err
	}

	processedRecord, err := transactionEventRecord(processed.Envelope, processed)
	if err != nil {
		return err
	}
	balanceRecord, err := walletEventRecord(balanceChanged.Envelope, balanceChanged)
	if err != nil {
		return err
	}
	if err := scope.Outbox().Append(ctx, processedRecord, balanceRecord); err != nil {
		return err
	}

	*outcome = outcomeResolved
	return nil
}

// finalizeRejection leva a pendência a REJECTED (estado terminal) com evento.
func (s *ResolvePendingReferencesService) finalizeRejection(
	ctx context.Context,
	scope ports.TxScope,
	pending *transaction.Transaction,
	code transaction.FailureCode,
	now time.Time,
	outcome *resolveOutcome,
) error {
	if err := pending.MarkRejected(code, now); err != nil {
		return err
	}
	if err := scope.Transactions().Update(ctx, pending); err != nil {
		return err
	}

	correlationID, err := s.correlationFor(ctx, pending)
	if err != nil {
		return err
	}
	rejectedEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	rejected, err := event.NewWagerTransactionRejected(rejectedEventID, correlationID, "", pending, code, now)
	if err != nil {
		return fmt.Errorf("%w: rejected event: %v", ports.ErrValidation, err)
	}
	record, err := transactionEventRecord(rejected.Envelope, rejected)
	if err != nil {
		return err
	}
	if err := scope.Outbox().Append(ctx, record); err != nil {
		return err
	}

	*outcome = outcomeRejected
	return nil
}

// rearmOrExpire reagenda a espera ou, ao esgotar o teto, REJEITA (§7).
