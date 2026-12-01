package bootstrap

import (
	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/usecases"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

var CoreUseCaseModule = fx.Module("usecases-core",
	// fx.As é obrigatório: os construtores devolvem tipos concretos e os consumidores
	// pedem interfaces — o Fx não infere essa ligação.
	fx.Provide(
		fx.Annotate(usecases.NewOpenWalletService, fx.As(new(ports.OpenWallet))),
		fx.Annotate(usecases.NewPlaceWagerOperationService, fx.As(new(ports.PlaceWagerOperation))),
		fx.Annotate(usecases.NewGetWalletService, fx.As(new(walletports.GetWallet))),
		fx.Annotate(usecases.NewGetWalletLedgerService, fx.As(new(walletports.GetWalletLedger))),
		fx.Annotate(usecases.NewGetWagerTransactionService, fx.As(new(ports.GetWagerTransaction))),
		fx.Annotate(usecases.NewGetWagerTransactionByExternalIDService, fx.As(new(ports.GetWagerTransactionByExternalID))),
		fx.Annotate(usecases.NewReconcileWalletService, fx.As(new(walletports.ReconcileWallet))),
	),
	// A configuração do caso de uso é um dado de política: fornecemos como valor.
	fx.Provide(func(cfg config.Config) usecases.PlaceWagerOperationConfig {
		return usecases.PlaceWagerOperationConfig{
			PendingReferenceBaseBackoff: cfg.PendingReferenceBaseBackoff,
		}
	}),
)

// WorkerUseCaseModule fornece os casos de uso de processo. Separado do core porque
// depende de ports.EventPublisher (SQS), que só existe no worker.
var WorkerUseCaseModule = fx.Module("usecases-worker",
	fx.Provide(
		fx.Annotate(NewEventPublisher, fx.As(new(ports.EventPublisher))),
		fx.Annotate(usecases.NewRelayOutboxService, fx.As(new(ports.RelayOutbox))),
		fx.Annotate(usecases.NewResolvePendingReferencesService, fx.As(new(ports.ResolvePendingReferences))),
	),
	fx.Provide(func(cfg config.Config) usecases.RelayOutboxConfig {
		return usecases.RelayOutboxConfig{
			BatchSize:   cfg.OutboxRelayBatchSize,
			Lease:       cfg.OutboxRelayLease,
			BaseBackoff: cfg.PendingReferenceBaseBackoff,
			MaxAttempts: cfg.OutboxRelayMaxAttempts,
		}
	}),
	fx.Provide(func(cfg config.Config) usecases.ResolvePendingReferencesConfig {
		return usecases.ResolvePendingReferencesConfig{
			BaseBackoff: cfg.PendingReferenceBaseBackoff,
			MaxAttempts: cfg.PendingReferenceMaxAttempts,
		}
	}),
)

// HTTPModule fornece handlers e router, e sobe o servidor no ciclo de vida.
