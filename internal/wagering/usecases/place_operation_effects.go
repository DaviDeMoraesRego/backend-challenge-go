package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/event"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (s *PlaceWagerOperationService) completeWithoutMovement(
	ctx context.Context,
	scope ports.TxScope,
	cmd ports.PlaceOperationCommand,
	parsed parsedOperation,
	correlationID string,
	now time.Time,
	w *wallet.Wallet,
	result *ports.PlaceOperationResult,
) error {
	tx, err := s.newTransactionEntity(ctx, parsed, now)
	if err != nil {
		return err
	}

	// O saldo observado é o próprio saldo da carteira (inalterado). Isso importa
	// porque o evento `WagerTransactionProcessed` é emitido para LOSS (§11).
	if err := tx.MarkProcessed(w.Balance(), now); err != nil {
		return err
	}

	if err := scope.Transactions().Insert(ctx, tx); err != nil {
		if errors.Is(err, ports.ErrAlreadyExists) {
			return errConcurrentOperationInsert
		}
		return err
	}

	processedEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	processed, err := event.NewWagerTransactionProcessed(processedEventID, correlationID, "", tx, w.Balance(), now)
	if err != nil {
		return fmt.Errorf("%w: processed event: %v", ports.ErrValidation, err)
	}
	record, err := transactionEventRecord(processed.Envelope, processed)
	if err != nil {
		return err
	}
	if err := scope.Outbox().Append(ctx, record); err != nil {
		return err
	}
	if err := s.markInboxCompleted(ctx, scope, cmd); err != nil {
		return err
	}

	*result = ports.PlaceOperationResult{
		TransactionID:    tx.ID(),
		State:            tx.State(),
		Balance:          w.Balance(),
		BalanceKnown:     true,
		IdempotentReplay: false,
	}
	return nil
}

// completeWithMovement conclui uma operação que moveu a carteira (BET, WIN,
// REFUND, ROLLBACK), persistindo saldo, ledger, transação e DOIS eventos.
func (s *PlaceWagerOperationService) completeWithMovement(
	ctx context.Context,
	scope ports.TxScope,
	cmd ports.PlaceOperationCommand,
	parsed parsedOperation,
	correlationID string,
	now time.Time,
	w *wallet.Wallet,
	movement wallet.Movement,
	resolvedReference transaction.OptionalID,
	result *ports.PlaceOperationResult,
) error {
	tx, err := s.newTransactionEntity(ctx, parsed, now)
	if err != nil {
		return err
	}
	// Referência interna resolvida (§6.3): preenchida APENAS em reversões, para
	// auditoria e para a regra de reversão única por referência.
	if resolvedReference.Valid {
		if err := tx.AttachResolvedReference(resolvedReference.Value, now); err != nil {
			return err
		}
	}
	if err := tx.MarkProcessed(movement.BalanceAfter(), now); err != nil {
		return err
	}

	// Ledger: construído A PARTIR DO MOVIMENTO — logo, descreve exatamente o que
	// a carteira fez, sem chance de divergência.
	entry, err := ledger.NewEntryFromMovement(w.ID(), tx.ID(), movement, now)
	if err != nil {
		return fmt.Errorf("%w: ledger entry: %v", ports.ErrValidation, err)
	}

	// Evento 1: operação concluída (§11) — agregado é a TRANSAÇÃO.
	processedEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	processed, err := event.NewWagerTransactionProcessed(processedEventID, correlationID, "", tx, movement.BalanceAfter(), now)
	if err != nil {
		return fmt.Errorf("%w: processed event: %v", ports.ErrValidation, err)
	}

	// Evento 2: saldo alterado (§11) — agregado é a CARTEIRA.
	balanceEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	balanceChanged, err := event.NewWalletBalanceChanged(
		balanceEventID, correlationID, processed.Envelope.EventID, w.ID(), tx.ID(), movement, now)
	if err != nil {
		return fmt.Errorf("%w: balance event: %v", ports.ErrValidation, err)
	}

	// A ordem importa: wallet_ledger_entries.transaction_id é FK para
	// wager_transactions.id, então a transação precisa existir ANTES do lançamento.
	// Sequência: saldo -> transação -> ledger -> outbox, tudo na mesma transação SQL.
	if err := scope.Wallets().Update(ctx, w); err != nil {
		return err
	}
	if err := scope.Transactions().Insert(ctx, tx); err != nil {
		if errors.Is(err, ports.ErrAlreadyExists) {
			return errConcurrentOperationInsert
		}
		return err
	}
	if err := scope.Ledger().Append(ctx, entry); err != nil {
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
	if err := s.markInboxCompleted(ctx, scope, cmd); err != nil {
		return err
	}

	*result = ports.PlaceOperationResult{
		TransactionID:    tx.ID(),
		State:            tx.State(),
		Balance:          movement.BalanceAfter(),
		BalanceKnown:     true,
		IdempotentReplay: false,
	}
	return nil
}

// reject persiste uma rejeição de negócio (§7) e emite o evento. Rejeição é um
// resultado, não um erro: a transação fica auditável com failureCode estável e o
// worker SQS pode remover a mensagem (§10).
