package usecases

import (
	"context"
	"errors"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (s *ResolvePendingReferencesService) resolveOne(
	ctx context.Context,
	id transaction.ID,
	now time.Time,
) (resolveOutcome, error) {
	outcome := outcomeSkipped

	err := s.uow.Execute(ctx, func(txCtx context.Context, scope ports.TxScope) error {
		// Leitura inicial (sem lock) só para descobrir a carteira a travar; quem decide
		// é a releitura pós-lock.
		initial, err := scope.Transactions().FindByID(txCtx, id)
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return nil
			}
			return err
		}
		if initial.State() != transaction.StatePendingReference {
			return nil
		}

		// 1) Travamos a CARTEIRA — o ponto de serialização por carteira (§8).
		w, err := scope.Wallets().LockByID(txCtx, initial.WalletID())
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				// Carteira sumiu (não deveria ocorrer); rejeitar é melhor que deixar presa.
				return s.finalizeRejection(txCtx, scope, initial, transaction.FailureWalletNotFound, now, &outcome)
			}
			return err
		}

		// 2) Releitura pós-lock: impede aplicação dupla.
		pending, err := scope.Transactions().FindByID(txCtx, id)
		if err != nil {
			return err
		}
		if pending.State() != transaction.StatePendingReference {
			// Outra instância concluiu enquanto esperávamos o lock: pular (nada foi aplicado).
			return nil
		}

		// 3) A referência chegou?
		reference, err := scope.Transactions().FindByProviderAndExternalID(
			txCtx, pending.ProviderID(), pending.ReferenceExternalTransactionID())
		if err != nil {
			if errors.Is(err, ports.ErrNotFound) {
				return s.rearmOrExpire(txCtx, scope, pending, transaction.FailureReferenceNotFound, now, &outcome)
			}
			return err
		}

		// 4) O estado da referência decide o desfecho.
		switch reference.State() {
		case transaction.StateProcessed:
			// Segue para validação e aplicação.

		case transaction.StateRejected, transaction.StateFailed:
			// A referência terminou sem sucesso: não há o que desfazer (§7).
			return s.finalizeRejection(txCtx, scope, pending, transaction.FailureReferenceNotProcessed, now, &outcome)

		default:
			// Ainda pendente (PENDING/PENDING_REFERENCE): pode concluir depois.
			return s.rearmOrExpire(txCtx, scope, pending, transaction.FailureReferenceStillPending, now, &outcome)
		}

		// 5) Conformidade — as MESMAS regras da entrada original (§7).
		if code := reversalConformanceFailure(intentOfTransaction(pending), reference); code != "" {
			return s.finalizeRejection(txCtx, scope, pending, code, now, &outcome)
		}

		// 6) Reversão duplicada: outra reversão já concluiu sobre esta referência?
		alreadyReversed, err := scope.Transactions().HasSuccessfulReversal(
			txCtx, pending.ProviderID(), pending.ReferenceExternalTransactionID())
		if err != nil {
			return err
		}
		if alreadyReversed {
			return s.finalizeRejection(txCtx, scope, pending, transaction.FailureDuplicateReversal, now, &outcome)
		}

		// 7) Movimento contrário ao original.
		var movement wallet.Movement
		if oppositeMovementFor(reference.Kind()) == wallet.Credit {
			movement, err = w.Credit(pending.Amount(), now)
		} else {
			movement, err = w.Debit(pending.Amount(), now)
			if errors.Is(err, wallet.ErrInsufficientFunds) {
				return s.finalizeRejection(txCtx, scope, pending, transaction.FailureReversalInsufficientFunds, now, &outcome)
			}
		}
		if err != nil {
			return err
		}

		return s.completeResolved(txCtx, scope, w, pending, reference, movement, now, &outcome)
	})

	return outcome, err
}

// completeResolved conclui a pendência com sucesso (§7 + §5.3/§5.4).
