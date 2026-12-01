package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/metrics"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/sqsworker"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func StartWorkers(
	lc fx.Lifecycle,
	consumer *sqsworker.Consumer,
	relay ports.RelayOutbox,
	resolver ports.ResolvePendingReferences,
	cfg config.Config,
	logger *slog.Logger,
	collector *metrics.Metrics,
) {
	// Contexto de vida do worker: cancelado no shutdown.
	workerCtx, cancel := context.WithCancel(context.Background())

	var wg sync.WaitGroup

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			logger.Info("iniciando workers",
				slog.Duration("outbox_interval", cfg.OutboxRelayInterval),
				slog.Duration("pending_reference_interval", cfg.PendingReferenceScanInterval),
			)

			// 1) Consumidor SQS.
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := consumer.Run(workerCtx); err != nil {
					logger.Error("consumidor sqs encerrou com erro", slog.String("error", err.Error()))
				}
			}()

			// 2) Relay do outbox. O caso de uso devolve um resumo da rodada (insumo das
			// métricas do §12); logar só quando há atividade evita poluir o log.
			wg.Add(1)
			go func() {
				defer wg.Done()
				runPeriodicLoop(workerCtx, "outbox relay", cfg.OutboxRelayInterval, logger,
					func(ctx context.Context) error {
						result, err := relay.Execute(ctx)
						if err != nil {
							return err
						}
						collector.ObserveOutboxRelay(result.Claimed, result.Published, result.Rescheduled, result.Failed)
						collector.ObserveOutboxLag(result.MaxLag)

						if result.Claimed > 0 {
							logger.Info("rodada do outbox relay",
								slog.Int("claimed", result.Claimed),
								slog.Int("published", result.Published),
								slog.Int("rescheduled", result.Rescheduled),
								slog.Int("failed", result.Failed),
							)
						}
						return nil
					})
			}()

			// 3) Worker de referências pendentes.
			wg.Add(1)
			go func() {
				defer wg.Done()
				runPeriodicLoop(workerCtx, "reference worker", cfg.PendingReferenceScanInterval, logger,
					func(ctx context.Context) error {
						result, err := resolver.Execute(ctx)
						if err != nil {
							return err
						}
						collector.ObserveReferences(result.Resolved, result.Rescheduled, result.Rejected, result.Failed)

						if result.Scanned > 0 {
							logger.Info("rodada do worker de referencias",
								slog.Int("scanned", result.Scanned),
								slog.Int("resolved", result.Resolved),
								slog.Int("rescheduled", result.Rescheduled),
								slog.Int("rejected", result.Rejected),
								slog.Int("failed", result.Failed),
							)
						}
						return nil
					})
			}()

			return nil
		},
		OnStop: func(stopCtx context.Context) error {
			logger.Info("encerrando workers: parando de buscar trabalho novo")
			cancel()

			done := make(chan struct{})
			go func() {
				wg.Wait()
				close(done)
			}()

			select {
			case <-done:
				logger.Info("workers encerrados com o trabalho em andamento concluido")
				return nil
			case <-stopCtx.Done():
				// Prazo estourado: encerrar é melhor que ficar preso. O trabalho não
				// concluído não se perde (a mensagem volta à fila; a pendência fica no banco).
				return fmt.Errorf("workers: encerramento excedeu o prazo: %w", stopCtx.Err())
			}
		},
	})
}

// runPeriodicLoop executa `run` a cada `interval` até o contexto ser cancelado. O
// defer Stop() evita goroutine leak; o select com o contexto faz o cancelamento
// interromper a espera, não só a próxima rodada.
func runPeriodicLoop(
	ctx context.Context,
	name string,
	interval time.Duration,
	logger *slog.Logger,
	run func(context.Context) error,
) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			// Cada rodada tem seu próprio prazo: uma rodada lenta não atrasa as seguintes
			// nem trava o shutdown.
			roundCtx, cancel := context.WithTimeout(ctx, interval)
			err := run(roundCtx)
			cancel()

			if err != nil {
				// Falha de rodada é registrada; a próxima tentativa vem no próximo tique.
				logger.Warn("rodada do worker falhou",
					slog.String("worker", name),
					slog.String("error", err.Error()),
				)
			}
		}
	}
}
