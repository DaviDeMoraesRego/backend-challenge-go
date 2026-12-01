package bootstrap

import (
	"context"
	"log/slog"

	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/awsclient"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/observability"
	outboundsqs "github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/sqs"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/sqsworker"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var SQSClientModule = fx.Module("sqs-client",
	fx.Provide(NewSQSClient),
	fx.Provide(NewSQSHealthCheck),
)

// SQSConsumerModule fornece o consumidor — apenas para o processo worker.
var SQSConsumerModule = fx.Module("sqs-consumer",
	fx.Provide(NewSQSConsumer),
)

// NewSQSClient cria o cliente SQS a partir da configuração.
func NewSQSClient(cfg config.Config) (SQSPublisherClient, error) {
	client, err := awsclient.NewSQSClient(context.Background(), cfg.SQSRegion, cfg.SQSEndpoint)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// SQSPublisherClient reúne as três interfaces que o cliente SQS atende (publicar,
// consumir, checar saúde). O SDK entrega um único tipo que satisfaz as três; declarar a
// união dá ao Fx um tipo único e permite injetar a mesma instância — não três clientes.
type SQSPublisherClient interface {
	outboundsqs.PublisherClient
	sqsworker.Client
	observability.SQSAttributeClient
}

// NewEventPublisher monta o publisher apontando para a fila de eventos.
func NewEventPublisher(client SQSPublisherClient, cfg config.Config) *outboundsqs.Publisher {
	return outboundsqs.NewPublisher(client, cfg.SQSEventsQueueURL)
}

// NewSQSConsumer monta o consumidor apontando para a fila de entrada.
func NewSQSConsumer(client SQSPublisherClient, place ports.PlaceWagerOperation, cfg config.Config, logger *slog.Logger) *sqsworker.Consumer {
	return sqsworker.NewConsumer(client, place, sqsworker.Config{
		QueueURL:          cfg.SQSQueueURL,
		ConsumerName:      cfg.SQSConsumerName,
		MaxMessages:       int32(cfg.SQSMaxMessages),
		WaitTimeSeconds:   int32(cfg.SQSWaitTimeSeconds),
		VisibilityTimeout: int32(cfg.SQSVisibilityTimeout),
	}, logger)
}

// NewSQSHealthCheck monta a verificação de disponibilidade do broker (§12).
func NewSQSHealthCheck(client SQSPublisherClient, cfg config.Config) *observability.SQSHealth {
	return observability.NewSQSHealth(client, cfg.SQSQueueURL)
}

// KeycloakModule fornece o validador de tokens (§2).
