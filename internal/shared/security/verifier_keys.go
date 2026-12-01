package security

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/ports"
)

func (v *Verifier) keyFor(ctx context.Context) jwt.Keyfunc {
	return func(token *jwt.Token) (any, error) {
		kid, ok := token.Header["kid"].(string)
		if !ok || kid == "" {
			return nil, fmt.Errorf("%w: token without kid", ErrUnauthenticated)
		}

		// Caminho quente: chave já em cache.
		if key := v.cachedKey(kid); key != nil {
			return key, nil
		}

		// `kid` desconhecida: pode ser rotação legítima do IdP. Re-buscamos,
		// respeitando o intervalo mínimo.
		if err := v.refresh(ctx); err != nil {
			return nil, err
		}

		if key := v.cachedKey(kid); key != nil {
			return key, nil
		}
		// `kid` continua desconhecida depois da busca: token não é deste IdP.
		return nil, fmt.Errorf("%w: unknown key id %q", ErrUnauthenticated, kid)
	}
}

func (v *Verifier) cachedKey(kid string) *rsa.PublicKey {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return v.keys[kid]
}

// refresh busca o JWKS e substitui o cache de chaves.
func (v *Verifier) refresh(ctx context.Context) error {
	v.mu.Lock()
	// Segunda checagem já com o lock: evita N requisições simultâneas disparando N
	// buscas ao IdP.
	if time.Since(v.lastFetch) < minRefreshInterval {
		v.mu.Unlock()
		return nil
	}
	v.mu.Unlock()

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, v.jwksURL, nil)
	if err != nil {
		return fmt.Errorf("keycloak: cannot build JWKS request: %w", err)
	}

	response, err := v.httpClient.Do(request)
	if err != nil {
		return fmt.Errorf("%w: cannot reach JWKS endpoint: %v", ports.ErrUnavailable, err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: JWKS endpoint returned %d", ports.ErrUnavailable, response.StatusCode)
	}

	var document jwksDocument
	if err := json.NewDecoder(response.Body).Decode(&document); err != nil {
		return fmt.Errorf("keycloak: invalid JWKS document: %w", err)
	}

	keys := make(map[string]*rsa.PublicKey, len(document.Keys))
	for _, key := range document.Keys {
		parsed, err := key.toRSAPublicKey()
		if err != nil {
			// Chave de outro tipo (EC, etc.) é ignorada, não fatal.
			continue
		}
		keys[key.Kid] = parsed
	}

	v.mu.Lock()
	v.keys = keys
	v.lastFetch = time.Now()
	v.mu.Unlock()

	return nil
}
