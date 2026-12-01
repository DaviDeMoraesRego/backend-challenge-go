package httpapi

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

type errorResponse struct {
	Code          string `json:"code"`
	Message       string `json:"message"`
	CorrelationID string `json:"correlationId,omitempty"`
}

func writeJSONError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, errorResponse{Code: code, Message: message})
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	// Os cabeçalhos já foram enviados; não há como trocar o status. O corpo parcial é
	// o melhor possível aqui.
	_ = json.NewEncoder(w).Encode(payload)
}

// mapErrorToStatus traduz os sentinelas da aplicação para status HTTP (§9). A tradução
// vive no adapter: status HTTP é detalhe de transporte.
func mapErrorToStatus(err error) (int, string) {
	switch {
	case errors.Is(err, ports.ErrValidation):
		// 422: a requisição é sintaticamente válida, mas o conteúdo não passa na
		// regra de negócio de entrada.
		return http.StatusUnprocessableEntity, "validation_error"

	case errors.Is(err, ports.ErrForbidden):
		return http.StatusForbidden, "forbidden"

	case errors.Is(err, ports.ErrNotFound):
		return http.StatusNotFound, "not_found"

	case errors.Is(err, ports.ErrConflict):
		return http.StatusConflict, "conflict"

	case errors.Is(err, ports.ErrUnavailable):
		return http.StatusServiceUnavailable, "unavailable"

	default:
		return http.StatusInternalServerError, "internal_error"
	}
}

func writeOperationError(w http.ResponseWriter, r *http.Request, logger *slog.Logger, err error) {
	status, code := mapErrorToStatus(err)

	if status >= 500 {
		logger.Error("erro ao processar requisicao",
			slog.String("correlation_id", correlationIDFromContext(r.Context())),
			slog.String("error", err.Error()),
		)
	}

	// A mensagem devolvida é GENÉRICA para 5xx: detalhes internos não vazam.
	message := err.Error()
	if status >= 500 {
		message = "unexpected server error"
	}

	writeJSONError(w, status, code, message)
}
