package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/security"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func withAuth(verifier TokenVerifier, logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawToken, err := bearerToken(r)
		if err != nil {
			// 401 sem detalhe: não informamos se o token está expirado, se a
			// assinatura é inválida ou se o emissor difere.
			w.Header().Set("WWW-Authenticate", `Bearer realm="wager"`)
			writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing or invalid credentials")
			return
		}

		principal, err := verifier.Verify(r.Context(), rawToken)
		if err != nil {
			logger.Warn("autenticacao recusada",
				slog.String("correlation_id", correlationIDFromContext(r.Context())),
				slog.String("error", err.Error()),
			)

			// Falha de INFRAESTRUTURA (JWKS inacessível) NÃO é "não autorizado":
			// é indisponibilidade. Devolver 401 faria o cliente achar que a
			// credencial é o problema e trocá-la em vão.
			if errors.Is(err, ports.ErrUnavailable) {
				writeJSONError(w, http.StatusServiceUnavailable, "unavailable", "authentication service unavailable")
				return
			}

			w.Header().Set("WWW-Authenticate", `Bearer realm="wager"`)
			writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing or invalid credentials")
			return
		}

		ctx := context.WithValue(r.Context(), principalKey, principal)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// bearerToken extrai o token do cabeçalho Authorization.
func bearerToken(r *http.Request) (string, error) {
	header := strings.TrimSpace(r.Header.Get("Authorization"))
	if header == "" {
		return "", security.ErrUnauthenticated
	}

	// `CutPrefix` devolve o resto e um booleano — mais claro que `strings.Split`,
	// que aceitaria "Bearer" solto ou com espaços extras.
	token, found := strings.CutPrefix(header, "Bearer ")
	if !found {
		return "", security.ErrUnauthenticated
	}
	token = strings.TrimSpace(token)
	if token == "" {
		return "", security.ErrUnauthenticated
	}
	return token, nil
}

// errorResponse é o envelope estável de erro: o cliente trata falhas pelo código, sem
// interpretar texto humano.
