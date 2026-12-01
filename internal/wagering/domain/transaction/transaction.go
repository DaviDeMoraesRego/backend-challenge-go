package transaction

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

var (
	ErrUninitialized = fmt.Errorf("transaction: uninitialized value")

	// ErrMissingReference: REFUND/ROLLBACK sem referência (§7).
	ErrMissingReference = fmt.Errorf("transaction: reversal requires a reference")

	// ErrUnexpectedReference: tipo não-reversão recebeu referência.
	ErrUnexpectedReference = fmt.Errorf("transaction: non-reversal must not carry a reference")

	// ErrInvalidAmount: valor em desacordo com a regra do tipo (§7).
	ErrInvalidAmount = fmt.Errorf("transaction: invalid amount for kind")

	// ErrLossAmountNotZero: LOSS exige valor exatamente "0.00" (§7).
	ErrLossAmountNotZero = fmt.Errorf("transaction: LOSS requires amount 0.00")

	// ErrOpeningRequiresPositiveAmount: abertura com saldo zero não gera OPENING (§9).
	ErrOpeningRequiresPositiveAmount = fmt.Errorf("transaction: OPENING requires a positive amount")

	// ErrOpeningNotAllowedExternally: OPENING enviado por HTTP/SQS (§6.3).
	ErrOpeningNotAllowedExternally = fmt.Errorf("transaction: OPENING is internal only")

	ErrMissingExternalMetadata = fmt.Errorf("transaction: external operation is missing required metadata")
	ErrInvalidTimestamp        = fmt.Errorf("transaction: invalid timestamp")
	ErrInvalidFailureCode      = fmt.Errorf("transaction: invalid failure code")
	ErrNegativeAttempts        = fmt.Errorf("transaction: negative attempts")

	// ErrInconsistentOrigin: origem incoerente com o tipo ou metadados (§6.3).
	ErrInconsistentOrigin = fmt.Errorf("transaction: inconsistent origin")
)

// OptionalMoney representa um Money que pode estar ausente (padrão sql.Null):
// valor + flag, em vez de ponteiro ambíguo entre nil e zero.
type OptionalMoney struct {
	Value money.Money
	Valid bool
}

func SomeMoney(m money.Money) OptionalMoney { return OptionalMoney{Value: m, Valid: true} }

func NoMoney() OptionalMoney { return OptionalMoney{} }

// Transaction é o agregado da operação de aposta (§6.3).
type Transaction struct {
	id     ID
	origin Origin
	kind   Kind
	state  State

	playerID wallet.PlayerID
	walletID wallet.ID
	amount   money.Money

	// Metadados externos (§6.3). Vazios quando origin == INTERNAL.
	providerID            ProviderID
	externalTransactionID ExternalTransactionID
	idempotencyKey        IdempotencyKey
	payloadHash           PayloadHash
	roundID               string
	gameID                string

	// Ligado ao pedido original (§12), não ao provedor: gerado no edge ou propagado
	// do SQS, precisa atravessar operações retomadas.
	correlationID string

	// Referência de reversão (§7).
	referenceExternalTransactionID ExternalTransactionID
	referenceTransactionID         OptionalID

	failureCode   FailureCode
	resultBalance OptionalMoney // saldo observado no processamento (§9)

	// Retomada durável de PENDING_REFERENCE (§7).
	attempts    int
	nextRetryAt time.Time // zero = sem agendamento

	createdAt   time.Time
	updatedAt   time.Time
	processedAt time.Time // zero = ainda não processada
}

// OptionalID representa a referência interna resolvida (pode não existir ainda).
type OptionalID struct {
	Value ID
	Valid bool
}

func SomeID(id ID) OptionalID { return OptionalID{Value: id, Valid: true} }

func NoID() OptionalID { return OptionalID{} }
