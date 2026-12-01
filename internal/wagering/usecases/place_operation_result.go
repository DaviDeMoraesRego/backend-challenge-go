package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/event"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func (s *PlaceWagerOperationService) reject(
	ctx context.Context,
	scope ports.TxScope,
	cmd ports.PlaceOperationCommand,
	parsed parsedOperation,
	correlationID string,
	now time.Time,
	code transaction.FailureCode,
	result *ports.PlaceOperationResult,
) error {
	tx, err := s.newTransactionEntity(ctx, parsed, now)
	if err != nil {
		return err
	}
	if err := tx.MarkRejected(code, now); err != nil {
		return err
	}

	if err := scope.Transactions().Insert(ctx, tx); err != nil {
		if errors.Is(err, ports.ErrAlreadyExists) {
			return errConcurrentOperationInsert
		}
		return err
	}

	rejectedEventID, err := s.ids.NewID(ctx)
	if err != nil {
		return fmt.Errorf("%w: event id", ports.ErrUnavailable)
	}
	rejected, err := event.NewWagerTransactionRejected(rejectedEventID, correlationID, "", tx, code, now)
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
	if err := s.markInboxCompleted(ctx, scope, cmd); err != nil {
		return err
	}

	// Rejeição não observa resultado financeiro: sem saldo (o replay devolveria um
	// número que não corresponde a nenhuma movimentação).
	*result = ports.PlaceOperationResult{
		TransactionID:    tx.ID(),
		State:            tx.State(),
		FailureCode:      code,
		BalanceKnown:     false,
		IdempotentReplay: false,
	}
	return nil
}

// newTransactionEntity constrói a transação em PENDING. Os efeitos (movimento, ledger,
// eventos) vêm depois e a entidade é persistida já em sua forma final — sem commit
// intermediário de aceite, como o §6.3 permite para operações sem dependências.
func (s *PlaceWagerOperationService) newTransactionEntity(
	ctx context.Context,
	parsed parsedOperation,
	now time.Time,
) (*transaction.Transaction, error) {
	// O contexto vem de fora (o da transação em curso): usar context.Background()
	// deixaria a geração do ID sem cancelamento/deadline do pedido original.
	idRaw, err := s.ids.NewID(ctx)
	if err != nil {
		return nil, fmt.Errorf("%w: transaction id", ports.ErrUnavailable)
	}
	id, err := transaction.NewID(idRaw)
	if err != nil {
		return nil, fmt.Errorf("%w: transaction id: %v", ports.ErrValidation, err)
	}

	tx, err := transaction.NewExternal(transaction.NewExternalParams{
		ID:                             id,
		Kind:                           parsed.kind,
		PlayerID:                       parsed.playerID,
		WalletID:                       parsed.walletID,
		Amount:                         parsed.amount,
		ProviderID:                     parsed.providerID,
		ExternalTransactionID:          parsed.externalID,
		IdempotencyKey:                 parsed.idempotencyKey,
		PayloadHash:                    parsed.payloadHash,
		RoundID:                        parsed.roundID,
		GameID:                         parsed.gameID,
		CorrelationID:                  parsed.correlationID,
		ReferenceExternalTransactionID: parsed.referenceExternalID,
		Now:                            now,
	})
	if err != nil {
		return nil, fmt.Errorf("%w: transaction: %v", ports.ErrValidation, err)
	}
	return tx, nil
}

// replayOf converte uma transação persistida no resultado de replay (§9).
func replayOf(tx *transaction.Transaction) ports.PlaceOperationResult {
	replay := ports.PlaceOperationResult{
		TransactionID:    tx.ID(),
		State:            tx.State(),
		FailureCode:      tx.FailureCode(),
		IdempotentReplay: true,
	}
	// §9: em replay de operação concluída, o saldo é o observado no processamento
	// original — vem do REGISTRO, não de uma nova consulta à carteira.
	if result := tx.ResultBalance(); result.Valid {
		replay.Balance = result.Value
		replay.BalanceKnown = true
	}
	return replay
}
