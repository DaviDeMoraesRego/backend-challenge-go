package httpapi

import (
	"log/slog"
	"net/http"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/metrics"
)

// statusRecorder captura o status e marca se a resposta já começou (evita segundo
// WriteHeader).
type statusRecorder struct {
	http.ResponseWriter
	status int
	wrote  bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wrote {
		return
	}
	r.status = status
	r.wrote = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(b []byte) (int, error) {
	if !r.wrote {
		r.status = http.StatusOK
		r.wrote = true
	}
	return r.ResponseWriter.Write(b)
}

// withLogging registra cada requisição com os identificadores do §12.
func withLogging(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(recorder, r)

		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}

		// Nível por resultado: 5xx é erro (precisa de ação), 4xx é aviso (o
		// cliente errou), 2xx/3xx é informativo. Isso mantém o alerta útil.
		level := slog.LevelInfo
		switch {
		case status >= 500:
			level = slog.LevelError
		case status >= 400:
			level = slog.LevelWarn
		}

		logger.Log(r.Context(), level, "requisicao http",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", status),
			slog.Duration("duration", time.Since(start)),
			slog.String("correlation_id", correlationIDFromContext(r.Context())),
			// NÃO registramos corpo, cabeçalhos de autorização nem payload
			// financeiro completo (§12: "não registre credenciais, dados
			// sensíveis ou payloads financeiros completos").
		)
	})
}

// withMetrics usa o PADRÃO da rota (`r.Pattern`, Go 1.22+), não o caminho concreto:
// com o caminho real, cada wallet viraria uma série nova e as métricas cresceriam sem
// limite.
func withMetrics(collector *metrics.Metrics, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w}

		next.ServeHTTP(recorder, r)

		status := recorder.status
		if status == 0 {
			status = http.StatusOK
		}

		route := r.Pattern
		if route == "" {
			// Rota não reconhecida (404 antes do mux casar): agrupamos para não
			// criar cardinalidade a partir de caminhos arbitrários de scanner.
			route = "unmatched"
		}
		collector.ObserveHTTP(r.Method, route, status, time.Since(start))
	})
}

// withAuth valida o Bearer token e injeta a identidade no contexto.
