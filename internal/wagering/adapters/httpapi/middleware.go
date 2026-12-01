// Ordem dos middlewares (mais externo -> mais interno):
// recover -> correlation -> log -> metrics -> auth -> handler.
//
// recover primeiro (panic vira 500 controlado); correlation antes do log (o log já
// tem o id); auth depois de log/metrics (tentativa negada é registrada e contada) e
// antes do handler (nenhum handler precisa lembrar de checar token).
package httpapi

import (
	"context"
	"log/slog"
	"net/http"
	"strings"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// contextKey é um tipo privado: string crua como chave permitiria a dois pacotes
// colidirem e sobrescreverem o valor um do outro.
type contextKey int

const (
	principalKey contextKey = iota
	correlationIDKey
)

func principalFromContext(ctx context.Context) (ports.Principal, bool) {
	principal, ok := ctx.Value(principalKey).(ports.Principal)
	return principal, ok
}

func correlationIDFromContext(ctx context.Context) string {
	value, _ := ctx.Value(correlationIDKey).(string)
	return value
}

// TokenVerifier é declarada no consumidor (não no adapter do Keycloak): define o
// mínimo necessário e permite injetar um verificador falso nos testes.
type TokenVerifier interface {
	Verify(ctx context.Context, rawToken string) (ports.Principal, error)
}

// withRecovery converte panic em 500 e mantém o processo de pé.
func withRecovery(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Recorder para não reescrever o cabeçalho: um panic após WriteHeader não pode
		// emitir o 500 de novo.
		recorder := &statusRecorder{ResponseWriter: w}
		defer func() {
			if p := recover(); p != nil {
				logger.Error("panic no handler",
					slog.Any("panic", p),
					slog.String("correlation_id", correlationIDFromContext(r.Context())),
					slog.String("path", r.URL.Path),
				)
				if !recorder.wrote {
					writeJSONError(recorder, http.StatusInternalServerError, "internal_error", "unexpected server error")
				}
			}
		}()
		next.ServeHTTP(recorder, r)
	})
}

// withCorrelation garante um identificador de rastreio por requisição: preserva o
// `X-Correlation-ID` do cliente ou gera um, para o rastro HTTP -> outbox -> SQS ->
// worker (§12).
func withCorrelation(idGenerator ports.IDGenerator, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		correlationID := strings.TrimSpace(r.Header.Get("X-Correlation-ID"))

		if correlationID == "" {
			generated, err := idGenerator.NewID(r.Context())
			if err != nil {
				// Sem id não conseguimos rastrear; ainda assim atendemos, porque
				// falhar aqui tiraria a API do ar por um detalhe de rastreio.
				correlationID = "unavailable"
			} else {
				correlationID = generated
			}
		}

		ctx := context.WithValue(r.Context(), correlationIDKey, correlationID)
		// Devolvemos o id no cabeçalho: o cliente consegue reportar um problema
		// citando exatamente o identificador que aparece nos nossos logs.
		w.Header().Set("X-Correlation-ID", correlationID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
