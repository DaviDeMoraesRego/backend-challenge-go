package usecases

import (
	"context"
	"errors"
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func (s *PlaceWagerOperationService) ensureInbox(ctx context.Context, scope ports.TxScope, cmd ports.PlaceOperationCommand) error {
	err := scope.Inbox().Register(ctx, cmd.InboxConsumer, cmd.InboxMessageID, cmd.InboxMessageHash)
	if err == nil {
		// Primeira vez que vemos esta mensagem.
		return nil
	}
	if !errors.Is(err, ports.ErrAlreadyExists) {
		return err
	}

	// REENTREGA: §10 exige verificar o hash. Mesmo messageId com corpo DIFERENTE é
	// mensagem inválida (rejeição permanente, DLQ) — nunca aplicação a mais.
	existing, err := scope.Inbox().Find(ctx, cmd.InboxConsumer, cmd.InboxMessageID)
	if err != nil {
		return err
	}
	if existing.MessageHash != cmd.InboxMessageHash {
		return fmt.Errorf("%w: inbox message %q redelivered with different content",
			ports.ErrValidation, cmd.InboxMessageID)
	}

	// Mesma mensagem, mesmo conteúdo: se o tratamento anterior concluiu, a consulta à
	// chave (4.2) devolve replay; se morreu no meio, o processamento segue e a
	// idempotência da transação garante que nada seja aplicado duas vezes.
	return nil
}

// markInboxCompleted marca a conclusão durável do tratamento (§6.5). Chamado nos
// estados terminais e também em PENDING_REFERENCE: o §6.5 permite concluir a mensagem
// quando a pendência já está persistida, pois o worker de referências assume a
// continuidade. Não marcar aqui faria a mensagem voltar para sempre.
func (s *PlaceWagerOperationService) markInboxCompleted(ctx context.Context, scope ports.TxScope, cmd ports.PlaceOperationCommand) error {
	if cmd.InboxConsumer == "" {
		return nil
	}
	return scope.Inbox().MarkProcessed(ctx, cmd.InboxConsumer, cmd.InboxMessageID)
}

// completeWithoutMovement conclui uma operação que NÃO movimenta a carteira (LOSS).
