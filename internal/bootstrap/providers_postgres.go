package bootstrap

import (
	"context"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/postgres"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var PostgresModule = fx.Module("postgres",
	fx.Provide(NewPostgresPool),
	// O construtor devolve o concreto e os casos de uso pedem ports.UnitOfWork; sem o
	// fx.As o Fx falha com "missing type: ports.UnitOfWork".
	fx.Provide(fx.Annotate(postgres.NewUnitOfWork, fx.As(new(ports.UnitOfWork)))),
)

// NewPostgresPool cria o pool e registra o fechamento no ciclo de vida. O OnStop é
// registrado na construção (antes dos servidores/workers que o usam): como o Fx executa
// os hooks em ordem inversa, o pool fecha por último (§4). Registrar na ordem errada
// produziria "pool is closed" durante o shutdown.
func NewPostgresPool(cfg config.Config, lc fx.Lifecycle, logger *slog.Logger) (*pgxpool.Pool, error) {
	pool, err := database.NewPool(context.Background(), database.PoolConfig{
		URL:      cfg.DatabaseURL,
		MaxConns: cfg.DatabaseMaxConns,
	})
	if err != nil {
		return nil, err
	}

	lc.Append(fx.Hook{
		OnStop: func(_ context.Context) error {
			logger.Info("fechando pool de conexoes")
			// Close espera as conexões em uso voltarem (encerramento gracioso).
			pool.Close()
			return nil
		},
	})

	return pool, nil
}

// SQSClientModule fornece o cliente SQS e o health check do broker. Entra nos dois
// processos: a API precisa do health check (§12), o worker do cliente para consumir e
// publicar. O Fx só constrói o que for pedido — na API, publisher e consumer não existem.
