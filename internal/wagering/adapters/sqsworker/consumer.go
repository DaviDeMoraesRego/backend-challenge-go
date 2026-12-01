// Política de destino da mensagem (§10):
//   - processou (PROCESSED/REJECTED/PENDING_REFERENCE) -> DeleteMessage (rejeição é
//     terminal; reentrega daria o mesmo resultado);
//   - erro TRANSITÓRIO (banco/broker fora) -> NÃO deletar (volta após o visibility
//     timeout, at-least-once, §3);
//   - mensagem inválida / erro permanente -> NÃO deletar (o maxReceiveCount leva à DLQ).
//
// Evita deletar numa falha transitória (perde a operação) ou manter numa rejeição de
// negócio (laço infinito).
package sqsworker

import (
	"context"
	"log/slog"
	"time"

	awssqs "github.com/aws/aws-sdk-go-v2/service/sqs"
	"github.com/aws/aws-sdk-go-v2/service/sqs/types"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// Client é o mínimo que o consumidor precisa do SDK (declarada pelo consumidor,
// testável com fake). Exportada: o composition root compõe o cliente único que serve
// publisher, consumer e health check.
type Client interface {
	ReceiveMessage(ctx context.Context, params *awssqs.ReceiveMessageInput, optFns ...func(*awssqs.Options)) (*awssqs.ReceiveMessageOutput, error)
	DeleteMessage(ctx context.Context, params *awssqs.DeleteMessageInput, optFns ...func(*awssqs.Options)) (*awssqs.DeleteMessageOutput, error)
}

// Config reúne os parâmetros de polling.
type Config struct {
	QueueURL          string
	ConsumerName      string
	MaxMessages       int32
	WaitTimeSeconds   int32
	VisibilityTimeout int32
}

// Consumer lê a fila e executa o caso de uso de operações.
type Consumer struct {
	client Client
	place  ports.PlaceWagerOperation
	cfg    Config
	logger *slog.Logger
}

func NewConsumer(client Client, place ports.PlaceWagerOperation, cfg Config, logger *slog.Logger) *Consumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Consumer{client: client, place: place, cfg: cfg, logger: logger}
}

// Run mantém o laço de polling até o contexto ser cancelado. Retorna `nil` no
// cancelamento: encerrar por SIGTERM é o caminho esperado, não uma falha.
func (c *Consumer) Run(ctx context.Context) error {
	c.logger.Info("sqs consumer iniciado",
		slog.String("queue_url", c.cfg.QueueURL),
		slog.String("consumer", c.cfg.ConsumerName),
	)

	for {
		// Checagem no topo do laço: durante o shutdown, paramos de BUSCAR trabalho
		// novo imediatamente, sem esperar uma rodada inteira (§4).
		if err := ctx.Err(); err != nil {
			c.logger.Info("sqs consumer encerrado")
			return nil
		}

		output, err := c.client.ReceiveMessage(ctx, &awssqs.ReceiveMessageInput{
			QueueUrl:            &c.cfg.QueueURL,
			MaxNumberOfMessages: c.cfg.MaxMessages,
			// Long polling: o broker segura a conexão até haver mensagem.
			WaitTimeSeconds: c.cfg.WaitTimeSeconds,
			// Prazo para concluirmos o commit antes de liberar a mensagem.
			VisibilityTimeout: c.cfg.VisibilityTimeout,
			// No pedido usamos QueueAttributeName; o mapa de message.Attributes é
			// indexado por MessageSystemAttributeName (tipos distintos no SDK v2).
			AttributeNames:        []types.QueueAttributeName{types.QueueAttributeNameAll},
			MessageAttributeNames: []string{"All"},
		})
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			// Erro TRANSITÓRIO de leitura: loga e recua antes de tentar de novo.
			// Repetir imediatamente num broker fora só piora a situação.
			c.logger.Error("falha ao ler da fila", slog.String("error", err.Error()))
			if !sleepWithContext(ctx, 2*time.Second) {
				return nil
			}
			continue
		}

		// Processamento sequencial dentro do lote: previsível e sem esgotar o pool de
		// conexões de uma instância (o paralelismo vem das instâncias).
		for _, message := range output.Messages {
			c.processMessage(ctx, message)
		}
	}
}

// processMessage trata UMA mensagem e decide seu destino.
