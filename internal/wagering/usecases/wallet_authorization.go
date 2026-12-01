package usecases

import (
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func authorizeTransactionAccess(principal ports.Principal, owner transaction.ProviderID) error {
	if principal.IsInternal() {
		return nil
	}
	if principal.IsProvider() && principal.ProviderID == owner.String() {
		return nil
	}
	// Mensagem sem detalhes do recurso: não vaza existência nem conteúdo.
	return fmt.Errorf("%w: transaction does not belong to the authenticated identity", ports.ErrForbidden)
}
