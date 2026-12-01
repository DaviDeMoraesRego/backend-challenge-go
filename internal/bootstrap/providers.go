// Composition root: os fx.Module ligam adapters concretos às portas. fx.Provide
// declara; fx.Invoke força a construção. fx.As vincula concreto a interface (o Fx não
// infere essa ligação). fx.Lifecycle registra OnStop, executados em ordem inversa à de
// registro (consumidores antes do recurso, §4). Há dois módulos de caso de uso porque o
// relay do outbox depende de um publisher (SQS) que só existe no worker.
package bootstrap

import (
	"log/slog"

	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/clock"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/idgen"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/observability"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// ObservabilityModule fornece o logger, o relógio, o gerador de ID e os health checks.
var ObservabilityModule = fx.Module("observability",
	fx.Provide(
		func(cfg config.Config) *slog.Logger {
			return observability.NewLogger(observability.LoggerConfig{
				Level:       cfg.LogLevel,
				ServiceName: "wager-backend",
			})
		},
		// Relógio e gerador de ID: concretos que satisfazem portas do domínio.
		fx.Annotate(clock.New, fx.As(new(ports.Clock))),
		fx.Annotate(idgen.New, fx.As(new(ports.IDGenerator))),
	),
)

// PostgresModule fornece o pool e a unidade de trabalho.
