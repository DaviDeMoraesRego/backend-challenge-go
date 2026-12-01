package transaction

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

type RehydrateParams struct {
	ID                             ID
	Origin                         Origin
	Kind                           Kind
	State                          State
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
	ReferenceExternalTransactionID ExternalTransactionID
	ReferenceTransactionID         OptionalID
	FailureCode                    FailureCode
	ResultBalance                  OptionalMoney
	Attempts                       int
	NextRetryAt                    time.Time
	CreatedAt                      time.Time
	UpdatedAt                      time.Time
	ProcessedAt                    time.Time
}

// Rehydrate reconstrói a transação do estado persistido. NÃO reaplica transições
// nem emite eventos (§6): apenas valida a consistência estrutural do que foi lido,
// falhando alto diante de estado impossível (kind, amount ou origem incoerentes).
func Rehydrate(p RehydrateParams) (*Transaction, error) {
	if err := validateID(p.ID); err != nil {
		return nil, err
	}
	if !p.Kind.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidKind, p.Kind)
	}
	if !p.State.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidState, p.State)
	}
	if !p.Origin.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInconsistentOrigin, p.Origin)
	}
	if p.Amount.Currency().IsZero() {
		return nil, fmt.Errorf("%w: amount has no currency", money.ErrUninitialized)
	}
	if err := validateAmountForKind(p.Kind, p.Amount); err != nil {
		return nil, err
	}
	if p.CreatedAt.IsZero() || p.UpdatedAt.IsZero() {
		return nil, fmt.Errorf("%w: timestamps", ErrInvalidTimestamp)
	}
	if p.Attempts < 0 {
		return nil, fmt.Errorf("%w: %d", ErrNegativeAttempts, p.Attempts)
	}
	if p.FailureCode != "" && !p.FailureCode.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrInvalidFailureCode, p.FailureCode)
	}
	// Coerência entre origem e metadados (§6.3).
	if p.Origin == OriginInternal && p.Kind != KindOpening {
		return nil, fmt.Errorf("%w: internal origin only allowed for OPENING, got %s", ErrInconsistentOrigin, p.Kind)
	}
	if p.Origin == OriginExternal {
		if isBlank(string(p.ProviderID)) || isBlank(string(p.ExternalTransactionID)) ||
			isBlank(string(p.IdempotencyKey)) || isBlank(string(p.PayloadHash)) {
			return nil, ErrMissingExternalMetadata
		}
	}

	return &Transaction{
		id:                             p.ID,
		origin:                         p.Origin,
		kind:                           p.Kind,
		state:                          p.State,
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
		referenceTransactionID:         p.ReferenceTransactionID,
		failureCode:                    p.FailureCode,
		resultBalance:                  p.ResultBalance,
		attempts:                       p.Attempts,
		nextRetryAt:                    p.NextRetryAt.UTC(),
		createdAt:                      p.CreatedAt.UTC(),
		updatedAt:                      p.UpdatedAt.UTC(),
		processedAt:                    p.ProcessedAt.UTC(),
	}, nil
}

// validateAmountForKind aplica a regra de valor por tipo (§7): LOSS exige zero; os
// demais externos exigem valor estritamente positivo.
func validateAmountForKind(kind Kind, amount money.Money) error {
	if kind == KindLoss {
		if !amount.IsZero() {
			return fmt.Errorf("%w: got %s", ErrLossAmountNotZero, amount)
		}
		return nil
	}
	if !amount.IsPositive() {
		return fmt.Errorf("%w: kind=%s requires a positive amount, got %s", ErrInvalidAmount, kind, amount)
	}
	return nil
}

func validateID(id ID) error {
	if _, err := NewID(string(id)); err != nil {
		return err
	}
	return nil
}

// Transições de estado são os únicos caminhos que alteram `state`; todas passam
// por State.validateTransition.

// MarkProcessed leva PENDING ou PENDING_REFERENCE para PROCESSED (§6.3),
// registrando o saldo observado no processamento (usado no replay do §9).
