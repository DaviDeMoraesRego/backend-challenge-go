package bootstrap

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/metrics"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/observability"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/security"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/adapters/httpapi"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var HTTPModule = fx.Module("http",
	fx.Provide(httpapi.NewHandlers),
	fx.Provide(NewRouter),
	fx.Provide(NewHealthChecks),
	fx.Invoke(StartHTTPServer),
)

// MetricsModule expõe o endpoint de métricas (§12).
var MetricsModule = fx.Module("metrics",
	fx.Provide(metrics.New),
	fx.Invoke(StartMetricsServer),
)

// StartMetricsServer sobe o servidor de métricas num endereço separado da API: /metrics
// não deve ficar no mesmo port que o tráfego de negócio — separar endpoints é
// pré-requisito para políticas de rede diferentes.
func StartMetricsServer(lc fx.Lifecycle, collector *metrics.Metrics, cfg config.Config, logger *slog.Logger) {
	if cfg.MetricsAddr == "" {
		// Endereço vazio desliga o servidor: útil em testes de composição.
		return
	}

	server := &http.Server{
		Addr:              cfg.MetricsAddr,
		Handler:           collector.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			listener, err := net.Listen("tcp", cfg.MetricsAddr)
			if err != nil {
				return fmt.Errorf("metrics: cannot bind %s: %w", cfg.MetricsAddr, err)
			}
			go func() {
				if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
					logger.Error("servidor de metricas encerrou", slog.String("error", err.Error()))
				}
			}()
			logger.Info("servidor de metricas iniciado", slog.String("addr", cfg.MetricsAddr))
			return nil
		},
		OnStop: func(ctx context.Context) error { return server.Shutdown(ctx) },
	})
}

// NewRouter monta o roteador com as dependências resolvidas.
func NewRouter(
	handlers *httpapi.Handlers,
	verifier *security.Verifier,
	ids ports.IDGenerator,
	logger *slog.Logger,
	collector *metrics.Metrics,
	checks []httpapi.HealthChecker,
) http.Handler {
	return httpapi.NewRouter(httpapi.RouterDeps{
		Handlers:     handlers,
		Verifier:     verifier,
		IDGenerator:  ids,
		Logger:       logger,
		Metrics:      collector,
		HealthChecks: checks,
	})
}

// NewHealthChecks agrupa as dependências verificáveis pelo readiness.
func NewHealthChecks(pool *pgxpool.Pool, sqsCheck *observability.SQSHealth) []httpapi.HealthChecker {
	return []httpapi.HealthChecker{
		observability.NewPostgresHealth(pool),
		sqsCheck,
	}
}

// StartHTTPServer sobe o servidor HTTP com lifecycle e shutdown gracioso. O net.Listen
// acontece dentro do OnStart e o erro é devolvido: sem isso, um ListenAndServe em
// goroutine falharia (porta ocupada) depois de o OnStart devolver sucesso, e a aplicação
// subiria "saudável" sem atender ninguém — falhar no bind é falhar na inicialização (§4).
func StartHTTPServer(lc fx.Lifecycle, router http.Handler, cfg config.Config, logger *slog.Logger) {
	server := &http.Server{
		Addr:    cfg.HTTPAddr,
		Handler: router,
		// ReadHeaderTimeout protege contra conexões que enviam cabeçalhos eternamente
		// (Slowloris); os demais limitam leitura, escrita e ociosidade.
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       cfg.HTTPReadTimeout,
		WriteTimeout:      cfg.HTTPWriteTimeout,
		IdleTimeout:       cfg.HTTPIdleTimeout,
	}

	lc.Append(fx.Hook{
		OnStart: func(_ context.Context) error {
			// net.Listen explícito: um bind que falha interrompe a inicialização, em vez
			// de deixar o processo de pé sem atender ninguém.
			listener, err := net.Listen("tcp", cfg.HTTPAddr)
			if err != nil {
				return fmt.Errorf("http: cannot bind %s: %w", cfg.HTTPAddr, err)
			}

			go func() {
				if err := server.Serve(listener); err != nil && err != http.ErrServerClosed {
					logger.Error("servidor http encerrou inesperadamente", slog.String("error", err.Error()))
				}
			}()

			logger.Info("servidor http iniciado", slog.String("addr", cfg.HTTPAddr))
			return nil
		},
		OnStop: func(ctx context.Context) error {
			// Shutdown para de aceitar novas conexões e espera as em andamento (§4).
			logger.Info("encerrando servidor http")
			return server.Shutdown(ctx)
		},
	})
}
