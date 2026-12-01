package ports

import (
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// OpenWalletCommand cria uma carteira. Campos em texto: a conversão para money.Money
// acontece no caso de uso.
type OpenWalletCommand struct {
	// Principal: a abertura é restrita ao serviço interno; senão ErrForbidden (§2).
	Principal Principal

	PlayerID        string
	InitialAmount   string // ex.: "1000.00"
	InitialCurrency string // ex.: "BRL"
	CorrelationID   string
}

// OpenWalletResult devolve a carteira recém-criada (§9).
type OpenWalletResult struct {
	WalletID wallet.ID
	PlayerID wallet.PlayerID
	Balance  money.Money
	Version  int64
}

// PlaceOperationCommand é a entrada única de operações, usada por HTTP e SQS. A chave
// de idempotência é explícita (HTTP: header `Idempotency-Key`; SQS: data.idempotencyKey,
// §10) — o servidor não a substitui por uma calculada (§9).
type PlaceOperationCommand struct {
	Principal Principal

	ProviderID                     string
	ExternalTransactionID          string
	IdempotencyKey                 string
	PlayerID                       string
	WalletID                       string
	RoundID                        string
	GameID                         string
	Kind                           string
	Amount                         string
	Currency                       string
	ReferenceExternalTransactionID string

	CorrelationID string
	CausationID   string

	// Inbox: preenchido apenas na entrada por SQS (§6.5/§10).
	InboxConsumer    string
	InboxMessageID   string
	InboxMessageHash string
}

// PlaceOperationResult é o resultado devolvido ao provedor (§9).
type PlaceOperationResult struct {
	TransactionID transaction.ID
	State         transaction.State

	// FailureCode só é preenchido quando o estado é REJECTED ou FAILED.
	FailureCode transaction.FailureCode

	// Balance é o saldo observado no processamento original — em replay, devolvido
	// igual, mesmo que a carteira já tenha mudado depois (§9).
	Balance money.Money

	// BalanceKnown é falso nas rejeições de negócio e em PENDING_REFERENCE (não houve
	// resultado a observar); nesse caso o adapter OMITE `balance` em vez de publicar um
	// "0.00" que o provedor leria como saldo real.
	BalanceKnown bool

	// IdempotentReplay: esta chamada não aplicou nada novo, só devolveu o resultado
	// persistido (§9).
	IdempotentReplay bool
}

// GetTransactionQuery busca uma transação pelo ID interno (§9).
type GetTransactionQuery struct {
	Principal     Principal
	TransactionID string
}

// GetTransactionByExternalIDQuery busca pelo par (providerId, externalTransactionId) (§9).
type GetTransactionByExternalIDQuery struct {
	Principal Principal

	// ProviderID vem da rota e é validado contra a identidade: um provedor só consulta
	// o próprio. O serviço interno pode informar qualquer um (§2).
	ProviderID            string
	ExternalTransactionID string
}

// TransactionView é a projeção de uma transação para consulta (§9). Inclui
// FailureCode e Correctable para o cliente acompanhar pendências e rejeições.
type TransactionView struct {
	TransactionID         transaction.ID
	ProviderID            transaction.ProviderID
	ExternalTransactionID transaction.ExternalTransactionID
	PlayerID              wallet.PlayerID
	WalletID              wallet.ID
	RoundID               string
	GameID                string
	Kind                  transaction.Kind
	State                 transaction.State
	Amount                money.Money
	ReferenceExternalID   transaction.ExternalTransactionID
	FailureCode           transaction.FailureCode
	Correctable           bool
	ResultBalance         money.Money
	HasResultBalance      bool
	Attempts              int
	NextRetryAt           time.Time
	CreatedAt             time.Time
	UpdatedAt             time.Time
	ProcessedAt           time.Time
}

// ResolvePendingReferencesResult resume uma rodada de resolução de pendências.
type ResolvePendingReferencesResult struct {
	Scanned     int
	Resolved    int
	Rescheduled int
	Rejected    int
	Failed      int
}

// RelayOutboxResult resume uma rodada do relay do outbox (§11).
type RelayOutboxResult struct {
	Claimed     int // reservados na rodada
	Published   int // entregues ao broker com sucesso
	Rescheduled int // falharam e foram reagendados com backoff
	Failed      int // esgotaram as tentativas e foram desistidos

	// MaxLag é o maior atraso da rodada (ocorrência -> publicação); alimenta
	// wager_outbox_lag_seconds.
	MaxLag time.Duration
}

// OutboxRecord é o registro de evento pronto para publicação. O payload vai já
// serializado (JSON snapshot imutável, §11): o conteúdo publicado é exatamente o
// gravado no commit, sem re-renderizar em republicações tardias.
type OutboxRecord struct {
	EventID       string
	AggregateType string
	AggregateID   string
	EventType     string
	EventVersion  int
	Payload       []byte
	CorrelationID string
	CausationID   string
	OccurredAt    time.Time
	Attempts      int
	NextAttemptAt time.Time
	PublishedAt   time.Time
}
