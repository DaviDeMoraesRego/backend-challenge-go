package bootstrap

import (
	"go.uber.org/fx"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/config"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/security"
)

var KeycloakModule = fx.Module("keycloak",
	fx.Provide(NewTokenVerifier),
)

// NewTokenVerifier cria o validador JWKS/RS256.
func NewTokenVerifier(cfg config.Config) (*security.Verifier, error) {
	return security.NewVerifier(cfg.KeycloakJWKSURL, cfg.KeycloakIssuer, nil)
}

// CoreUseCaseModule fornece os casos de uso usados por API e worker.
