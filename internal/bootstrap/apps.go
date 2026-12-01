// Dois processos (api, worker) com perfis de recurso e escala distintos: a API usa
// conexões HTTP curtas, o worker conexões longas com broker e banco. Binários separados
// atendem ao §8 ("três processos independentes"). O worker roda três laços — consumer
// SQS (§10), relay do outbox (§11) e worker de referências (§7) — compartilhando o mesmo
// pool: a serialização por carteira é feita por locks no banco, não por isolamento.
package bootstrap

import (
	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
)

// NewAPIApp monta o processo da API. A configuração chega já carregada (fx.Supply):
// assim existe uma única leitura/validação, e não uma por módulo.
func NewAPIApp(cfg config.Config) *fx.App {
	return fx.New(
		fx.Supply(cfg),
		ObservabilityModule,
		MetricsModule,
		PostgresModule,
		SQSClientModule, // readiness verifica o broker (§12)
		KeycloakModule,
		CoreUseCaseModule,
		HTTPModule,
	)
}

// NewWorkerApp monta o processo dos workers. Não inclui KeycloakModule: o worker não
// atende HTTP nem valida token — o controle de acesso à mensageria é do broker (§2).
func NewWorkerApp(cfg config.Config) *fx.App {
	return fx.New(
		fx.Supply(cfg),
		ObservabilityModule,
		MetricsModule,
		PostgresModule,
		SQSClientModule,
		SQSConsumerModule,
		CoreUseCaseModule,
		WorkerUseCaseModule,
		WorkerModule,
	)
}

// WorkerModule sobe os laços do worker no ciclo de vida.
var WorkerModule = fx.Module("workers",
	fx.Invoke(StartWorkers),
)

// StartWorkers sobe os três laços e garante o encerramento ordenado (§4): cancel()
// sinaliza a todos pararem de buscar trabalho novo; o WaitGroup espera o trabalho em
// andamento terminar; só então o hook devolve e o Fx fecha o pool (registrado antes).
// O select com stopCtx.Done() impede um laço travado de segurar o shutdown — o trabalho
// não concluído é retomado pela próxima instância (mensagem volta à fila, pendência no banco).
