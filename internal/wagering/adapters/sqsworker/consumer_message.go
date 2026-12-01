package sqsworker

import (
	"context"
	"errors"
	"log/slog"
	"time"

	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func (c *Consumer) processMessage(ctx context.Context, message types.Message) {
	// Prazo por mensagem alinhado ao visibility timeout: uma mensagem travada não
	// segura o worker (além do prazo ela já seria reentregue).
	if c.cfg.VisibilityTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, time.Duration(c.cfg.VisibilityTimeout)*time.Second)
		defer cancel()
	}

	if message.Body == nil {
		c.logger.Error("mensagem sem corpo; deixando para a DLQ")
		return
	}
	body := *message.Body
	receiveCount := receiveCount(message)

	envelope, err := parseEnvelope(body)
	if err != nil {
		// MENSAGEM INVÁLIDA: nenhum retry a torna válida. Não deletamos — o
		// maxReceiveCount do redrive a leva à DLQ (§10), preservando a evidência.
		c.logger.Error("mensagem invalida; sera enviada a DLQ apos esgotar tentativas",
			slog.String("sqs_message_id", sqsMessageID(message)),
			slog.Int("receive_count", receiveCount),
			slog.String("error", err.Error()),
		)
		return
	}

	// Identidade INTERNA: quem acessa o broker é o próprio sistema (§2). O providerId
	// vem do corpo e as regras de negócio seguem aplicadas no consumidor — o broker
	// controla acesso, não negócio.
	command := ports.PlaceOperationCommand{
		Principal: ports.Principal{Scope: ports.ScopeInternal},

		ProviderID:                     envelope.Data.ProviderID,
		ExternalTransactionID:          envelope.Data.ExternalTransactionID,
		IdempotencyKey:                 envelope.Data.IdempotencyKey,
		PlayerID:                       envelope.Data.PlayerID,
		WalletID:                       envelope.Data.WalletID,
		RoundID:                        envelope.Data.RoundID,
		GameID:                         envelope.Data.GameID,
		Kind:                           envelope.Data.Kind,
		Amount:                         envelope.Data.Money.Amount,
		Currency:                       envelope.Data.Money.Currency,
		ReferenceExternalTransactionID: envelope.Data.ReferenceExternalTransactionID,

		CorrelationID: envelope.MessageID,

		// Inbox (§6.5/§10): a identidade durável da mensagem é o `messageId` do
		// ENVELOPE, e o hash do corpo detecta reentrega com conteúdo diferente.
		InboxConsumer:    c.cfg.ConsumerName,
		InboxMessageID:   envelope.MessageID,
		InboxMessageHash: hashOf(body),
	}

	result, err := c.place.Execute(ctx, command)
	switch {
	case err == nil:
		// Inclui PROCESSED, REJECTED e PENDING_REFERENCE: os três são conclusões
		// duráveis (rejeição é terminal §10; a pendência já foi persistida §6.5).
		c.logger.Info("mensagem processada",
			slog.String("transaction_id", result.TransactionID.String()),
			slog.String("state", result.State.String()),
			slog.String("failure_code", result.FailureCode.String()),
			slog.Bool("idempotent_replay", result.IdempotentReplay),
			slog.String("correlation_id", envelope.MessageID),
		)
		c.deleteMessage(ctx, message, envelope.MessageID)

	case errors.Is(err, ports.ErrUnavailable):
		// TRANSITÓRIO: NÃO deletar. A mensagem reaparece após o visibility timeout e
		// será retentada — possivelmente por outra instância.
		c.logger.Warn("falha transitoria; mensagem sera reentregue",
			slog.String("sqs_message_id", sqsMessageID(message)),
			slog.Int("receive_count", receiveCount),
			slog.String("error", err.Error()),
		)

	default:
		// PERMANENTE (validação, conflito de idempotência, mensagem inválida):
		// retry não muda o resultado. Deixamos a mensagem seguir para a DLQ.
		c.logger.Error("erro permanente; mensagem sera enviada a DLQ",
			slog.String("sqs_message_id", sqsMessageID(message)),
			slog.Int("receive_count", receiveCount),
			slog.String("error", err.Error()),
		)
	}
}

// deleteMessage remove a mensagem da fila DEPOIS do commit (§10).
func (c *Consumer) deleteMessage(ctx context.Context, message types.Message, correlationID string) {
	receiptHandle := message.ReceiptHandle
	if receiptHandle == nil {
		c.logger.Error("mensagem sem receipt handle; nao foi possivel remover")
		return
	}

	// Best-effort: se falhar, a mensagem é reentregue e a idempotência transforma o
	// reprocessamento em replay — sem efeito duplicado.
	if _, err := c.client.DeleteMessage(ctx, &awssqs.DeleteMessageInput{
		QueueUrl:      &c.cfg.QueueURL,
		ReceiptHandle: receiptHandle,
	}); err != nil {
		c.logger.Warn("falha ao remover mensagem da fila",
			slog.String("correlation_id", correlationID),
			slog.String("error", err.Error()),
		)
	}
}

// messageEnvelope espelha o contrato do §10.
