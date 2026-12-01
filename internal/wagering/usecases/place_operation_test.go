// Testes das regras aplicacionais de operações (sem banco): autorização (§2), política
// de valor por tipo (§7), idempotência/replay/conflito (§9), reversões (§7) e
// equivalência HTTP/SQS (§10). Não prova atomicidade nem concorrência entre processos
// — isso é coberto contra o Postgres real.
package usecases

import (
	"context"
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// placeOK executa a operação exigindo sucesso de execução (rejeição de negócio é
// resultado válido, não erro).
func (h *harness) placeOK(t *testing.T, cmd ports.PlaceOperationCommand) ports.PlaceOperationResult {
	t.Helper()
	result, err := h.place.Execute(context.Background(), cmd)
	if err != nil {
		t.Fatalf("place.Execute unexpected error: %v", err)
	}
	return result
}
