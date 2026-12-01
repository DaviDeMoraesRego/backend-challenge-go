// Decisões de segurança: RS256 fixado (evita confusão de algoritmo: "alg":"none" ou
// HMAC com a chave pública), issuer validado (amarra o token a este sistema) e JWKS
// resolvido por `kid` com intervalo mínimo entre buscas (kid inexistente não vira DoS
// contra o IdP). O JWKS (n e e em base64url) é montado à mão — ~40 linhas — e o parsing
// do JWT fica com golang-jwt/jwt/v5, a parte criptográfica sensível.
package security

import (
	"context"
	"crypto/rsa"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/ports"
)

var (
	// ErrUnauthenticated: token ausente, malformado, expirado ou com assinatura
	// inválida. O adapter HTTP traduz para 401.
	ErrUnauthenticated = errors.New("keycloak: unauthenticated")

	// ErrUnknownScope: token válido, mas sem a claim que define o escopo.
	ErrUnknownScope = errors.New("keycloak: unknown service scope")
)

// minRefreshInterval: sem ele, tokens com `kid` inexistente fariam o serviço martelar
// o IdP a cada requisição (amplificação que derruba a autenticação).
const minRefreshInterval = 30 * time.Second

type Verifier struct {
	issuer     string
	jwksURL    string
	httpClient *http.Client

	mu        sync.RWMutex
	keys      map[string]*rsa.PublicKey
	lastFetch time.Time
}

func NewVerifier(jwksURL, issuer string, httpClient *http.Client) (*Verifier, error) {
	if jwksURL == "" || issuer == "" {
		return nil, fmt.Errorf("keycloak: jwksURL and issuer are required")
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 5 * time.Second}
	}
	return &Verifier{
		issuer:     issuer,
		jwksURL:    jwksURL,
		httpClient: httpClient,
		keys:       make(map[string]*rsa.PublicKey),
	}, nil
}

// Verify valida o token e devolve a identidade autenticada.
func (v *Verifier) Verify(ctx context.Context, rawToken string) (ports.Principal, error) {
	if rawToken == "" {
		return ports.Principal{}, fmt.Errorf("%w: missing token", ErrUnauthenticated)
	}

	parsed, err := jwt.Parse(rawToken, v.keyFor(ctx),
		// Fixa RS256: impede o ataque de confusão de algoritmo.
		jwt.WithValidMethods([]string{"RS256"}),
		// Amarra o token a ESTE emissor.
		jwt.WithIssuer(v.issuer),
		// Exige `exp`: token sem expiração é aceito para sempre se vazar.
		jwt.WithExpirationRequired(),
	)
	if err != nil {
		// Indisponibilidade do IdP (JWKS fora) precisa continuar como ErrUnavailable
		// para virar 503, não 401. Embrulhar com `%v` perderia a cadeia de errors.Is.
		if errors.Is(err, ports.ErrUnavailable) {
			return ports.Principal{}, err
		}
		// A biblioteca distingue expirado de assinatura inválida (útil no log), mas ao
		// cliente devolvemos o mesmo 401, sem pistas do motivo.
		return ports.Principal{}, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	if !parsed.Valid {
		return ports.Principal{}, fmt.Errorf("%w: invalid token", ErrUnauthenticated)
	}

	claims, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return ports.Principal{}, fmt.Errorf("%w: unexpected claims type", ErrUnauthenticated)
	}

	// A claim `service_scope` distingue os dois mundos de acesso (§2). Ela vem
	// dos protocol mappers do realm (deploy/keycloak/realm-export.json).
	scope := claimString(claims, "service_scope")
	principal := ports.Principal{
		Scope:      ports.Scope(scope),
		ProviderID: claimString(claims, "provider_id"),
	}

	switch principal.Scope {
	case ports.ScopeInternal:
		return principal, nil

	case ports.ScopeProvider:
		// Um provedor SEM `provider_id` não pode ser autorizado a nada: não
		// saberíamos em nome de quem ele age. Recusar é a única resposta segura.
		if principal.ProviderID == "" {
			return ports.Principal{}, fmt.Errorf("%w: provider identity without provider_id claim", ErrUnauthenticated)
		}
		return principal, nil

	default:
		return ports.Principal{}, fmt.Errorf("%w: %q", ErrUnknownScope, scope)
	}
}

// keyFor resolve a chave pública pelo `kid` do cabeçalho (o identificador que o IdP
// publicou). A assinatura não recebe contexto — daí o contexto de cache interno.
