package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

var _ ports.PlaceWagerOperation = (*PlaceWagerOperationService)(nil)

// errConcurrentOperationInsert: corrida perdida no índice único da chave de
// idempotência (outra requisição inseriu a mesma operação). Não é conflito para o
// cliente: repetimos o bloco numa nova transação, que encontrará o vencedor e
// devolverá o replay. Por isso não é exposto nos adapters.
var errConcurrentOperationInsert = errors.New("usecase: concurrent insert of the same operation")

// PlaceWagerOperationConfig reúne os parâmetros de política do caso de uso.
type PlaceWagerOperationConfig struct {
	// PendingReferenceBaseBackoff é a base do backoff exponencial em PENDING_REFERENCE (§7).
	PendingReferenceBaseBackoff time.Duration
}

// comDefaults concentra os defaults num só lugar, tornando a política auditável.
func (c PlaceWagerOperationConfig) comDefaults() PlaceWagerOperationConfig {
	if c.PendingReferenceBaseBackoff <= 0 {
		c.PendingReferenceBaseBackoff = 2 * time.Second
	}
	return c
}

type PlaceWagerOperationService struct {
	uow     ports.UnitOfWork
	clock   ports.Clock
	ids     ports.IDGenerator
	backoff time.Duration
}

// NewPlaceWagerOperationService monta o caso de uso com a política de backoff.
func NewPlaceWagerOperationService(
	uow ports.UnitOfWork,
	clock ports.Clock,
	ids ports.IDGenerator,
	cfg PlaceWagerOperationConfig,
) *PlaceWagerOperationService {
	resolved := cfg.comDefaults()
	return &PlaceWagerOperationService{
		uow:     uow,
		clock:   clock,
		ids:     ids,
		backoff: resolved.PendingReferenceBaseBackoff,
	}
}

// parsedOperation é a operação já convertida para tipos de domínio: o parsing
// acontece uma vez, antes da transação, e os métodos internos recebem dados validados.
func (s *PlaceWagerOperationService) Execute(ctx context.Context, cmd ports.PlaceOperationCommand) (ports.PlaceOperationResult, error) {
	// 1) Autorização (§2): provedor só opera em nome de si mesmo (compara a claim do
	// token com o providerId do payload); identidade interna é permitida (worker SQS).
	switch {
	case cmd.Principal.IsProvider():
		if cmd.Principal.ProviderID != cmd.ProviderID {
			return ports.PlaceOperationResult{}, fmt.Errorf(
				"%w: identity %q cannot operate on behalf of provider %q",
				ports.ErrForbidden, cmd.Principal.ProviderID, cmd.ProviderID)
		}
	case cmd.Principal.IsInternal():
		// Autorizado: o serviço interno responde pelo sistema como um todo.
	default:
		return ports.PlaceOperationResult{}, fmt.Errorf("%w: unknown scope %q",
			ports.ErrForbidden, cmd.Principal.Scope)
	}

	// 2) Parsing estrito: único ponto de conversão texto -> domínio.
	parsed, err := parseOperation(cmd)
	if err != nil {
		return ports.PlaceOperationResult{}, err
	}

	// Correlação de rastreio (§12): se o adapter não injetou, geramos.
	correlationID := cmd.CorrelationID
	if correlationID == "" {
		correlationID, err = s.ids.NewID(ctx)
		if err != nil {
			return ports.PlaceOperationResult{}, fmt.Errorf("%w: correlation id", ports.ErrUnavailable)
		}
	}

	// Capturado uma vez e reutilizado em carteira, ledger, transação e eventos.
	now := s.clock.Now()

	// A correlação acompanha a transação persistida (permite retomar PENDING_REFERENCE
	// com o mesmo rastro, §12).
	parsed.correlationID = correlationID

	// Declarado fora do closure: é a comunicação entre o bloco transacional e o chamador.
	var result ports.PlaceOperationResult

	run := func(txCtx context.Context, scope ports.TxScope) error {
		return s.executeInScope(txCtx, scope, cmd, parsed, correlationID, now, &result)
	}

	// Repetição limitada para as corridas residuais. A re-checagem dentro do lock
	// resolve o caso comum (mesma carteira serializada); esta repetição cobre os
	// caminhos sem lock para serializar (ex.: carteira inexistente, em que duas
	// requisições com a mesma chave tentariam inserir a rejeição ao mesmo tempo).
	// Limite baixo de propósito: se 3 tentativas falharem, propagamos o erro (503).
	const maxInsertAttempts = 3

	// `err` já existe (vem do parseOperation); atribuímos com `=` — redeclarar com
	// `:=` criaria outra variável e descartaria o resultado.
	for attempt := 0; attempt < maxInsertAttempts; attempt++ {
		err = s.uow.Execute(ctx, run)
		if !errors.Is(err, errConcurrentOperationInsert) {
			break
		}
	}
	if err != nil {
		return ports.PlaceOperationResult{}, err
	}
	return result, nil
}

// parseOperation converte a entrada textual em tipos de domínio. Vive aqui (não nos
// adapters) para HTTP e SQS aplicarem as mesmas regras (§10), sem dois pontos de
// verdade que divergem.
