package usecases

import (
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// Limites da paginação do extrato: o §9 exige cursor opaco; o teto evita que um
// cliente peça "todo o histórico" e derrube a API.
const (
	defaultLedgerLimit = 50
	maxLedgerLimit     = 200
)

// requireInternal centraliza a autorização de acesso a dados de carteira (§2).
func requireInternal(principal ports.Principal, operation string) error {
	if !principal.IsInternal() {
		return fmt.Errorf("%w: %s requires the internal service scope", ports.ErrForbidden, operation)
	}
	return nil
}

// normalizeLimit aplica o default e o teto da paginação.
func normalizeLimit(limit int) int {
	if limit <= 0 {
		return defaultLedgerLimit
	}
	if limit > maxLedgerLimit {
		return maxLedgerLimit
	}
	return limit
}
