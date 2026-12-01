package transaction

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// -----------------------------------------------------------------------------
// Construção
// -----------------------------------------------------------------------------

// NewExternalParams reúne os campos de uma operação de PROVEDOR (HTTP/SQS).
type NewExternalParams struct {
	ID                             ID
	Kind                           Kind
	PlayerID                       wallet.PlayerID
	WalletID                       wallet.ID
	Amount                         money.Money
	ProviderID                     ProviderID
	ExternalTransactionID          ExternalTransactionID
	IdempotencyKey                 IdempotencyKey
	PayloadHash                    PayloadHash
	RoundID                        string
	GameID                         string
	CorrelationID                  string
	ReferenceExternalTransactionID ExternalTransactionID // obrigatório p/ REFUND/ROLLBACK
	Now                            time.Time
}

// NewExternal cria uma operação externa em PENDING. As regras do §7 dependentes do
// tipo vivem aqui: valor zero só em LOSS, positivo nos demais, e referência
// obrigatória em reversões e proibida nos demais tipos.
func NewExternal(p NewExternalParams) (*Transaction, error) {
	// Tipo precisa existir e não pode ser OPENING (§6.3).
	if !p.Kind.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidKind, p.Kind)
	}
	if p.Kind.IsInternal() {
		return nil, fmt.Errorf("%w: kind=%s", ErrOpeningNotAllowedExternally, p.Kind)
	}

	if err := validateID(p.ID); err != nil {
		return nil, err
	}
	if isBlank(string(p.PlayerID)) {
		return nil, fmt.Errorf("%w: player id", ErrInvalidID)
	}
	if isBlank(string(p.WalletID)) {
		return nil, fmt.Errorf("%w: wallet id", ErrInvalidID)
	}

	// Metadados externos obrigatórios (§6.3).
	if isBlank(string(p.ProviderID)) {
		return nil, fmt.Errorf("%w: providerId", ErrMissingExternalMetadata)
	}
	if isBlank(string(p.ExternalTransactionID)) {
		return nil, fmt.Errorf("%w: externalTransactionId", ErrMissingExternalMetadata)
	}
	if isBlank(string(p.IdempotencyKey)) {
		return nil, fmt.Errorf("%w: idempotencyKey", ErrMissingExternalMetadata)
	}
	if isBlank(string(p.PayloadHash)) {
		return nil, fmt.Errorf("%w: payloadHash", ErrMissingExternalMetadata)
	}
	if isBlank(p.RoundID) {
		return nil, fmt.Errorf("%w: roundId", ErrMissingExternalMetadata)
	}
	if isBlank(p.GameID) {
		return nil, fmt.Errorf("%w: gameId", ErrMissingExternalMetadata)
	}

	if p.Now.IsZero() {
		return nil, fmt.Errorf("%w: creation time", ErrInvalidTimestamp)
	}
	if p.Amount.Currency().IsZero() {
		return nil, fmt.Errorf("%w: amount has no currency", money.ErrUninitialized)
	}
	if err := validateAmountForKind(p.Kind, p.Amount); err != nil {
		return nil, err
	}

	// Referência obrigatória em reversões, proibida nos demais tipos.
	if p.Kind.IsReversal() {
		if isBlank(string(p.ReferenceExternalTransactionID)) {
			return nil, fmt.Errorf("%w: kind=%s", ErrMissingReference, p.Kind)
		}
	} else if !isBlank(string(p.ReferenceExternalTransactionID)) {
		return nil, fmt.Errorf("%w: kind=%s", ErrUnexpectedReference, p.Kind)
	}

	now := p.Now.UTC()
	return &Transaction{
		id:                             p.ID,
		origin:                         OriginExternal,
		kind:                           p.Kind,
		state:                          StatePending, // §6.3: inicia em PENDING
		playerID:                       p.PlayerID,
		walletID:                       p.WalletID,
		amount:                         p.Amount,
		providerID:                     p.ProviderID,
		externalTransactionID:          p.ExternalTransactionID,
		idempotencyKey:                 p.IdempotencyKey,
		payloadHash:                    p.PayloadHash,
		roundID:                        p.RoundID,
		gameID:                         p.GameID,
		correlationID:                  p.CorrelationID,
		referenceExternalTransactionID: p.ReferenceExternalTransactionID,
		referenceTransactionID:         NoID(),
		resultBalance:                  NoMoney(),
		attempts:                       0,
		createdAt:                      now,
		updatedAt:                      now,
	}, nil
}

// NewOpeningParams reúne os campos da ABERTURA INTERNA de carteira (§6.3/§9).
type NewOpeningParams struct {
	ID       ID
	PlayerID wallet.PlayerID
	WalletID wallet.ID
	Amount   money.Money
	Now      time.Time
}

// NewOpening cria a transação de abertura já em PROCESSED: a abertura é atômica
// com a criação da carteira, sem etapa assíncrona (§9). Exige valor positivo —
// saldo inicial zero não gera OPENING, então o chamador só invoca aqui nesse caso.
func NewOpening(p NewOpeningParams) (*Transaction, error) {
	if err := validateID(p.ID); err != nil {
		return nil, err
	}
	if isBlank(string(p.PlayerID)) {
		return nil, fmt.Errorf("%w: player id", ErrInvalidID)
	}
	if isBlank(string(p.WalletID)) {
		return nil, fmt.Errorf("%w: wallet id", ErrInvalidID)
	}
	if p.Now.IsZero() {
		return nil, fmt.Errorf("%w: creation time", ErrInvalidTimestamp)
	}
	if p.Amount.Currency().IsZero() {
		return nil, fmt.Errorf("%w: amount has no currency", money.ErrUninitialized)
	}
	if !p.Amount.IsPositive() {
		return nil, fmt.Errorf("%w: got %s", ErrOpeningRequiresPositiveAmount, p.Amount)
	}

	now := p.Now.UTC()
	return &Transaction{
		id:                     p.ID,
		origin:                 OriginInternal,
		kind:                   KindOpening,
		state:                  StateProcessed, // terminal direto: não há etapa assíncrona
		playerID:               p.PlayerID,
		walletID:               p.WalletID,
		amount:                 p.Amount,
		resultBalance:          SomeMoney(p.Amount),
		referenceTransactionID: NoID(),
		createdAt:              now,
		updatedAt:              now,
		processedAt:            now,
	}, nil
}

// RehydrateParams reúne o ESTADO COMPLETO lido do banco.
