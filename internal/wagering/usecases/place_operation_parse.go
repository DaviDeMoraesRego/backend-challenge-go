package usecases

import (
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

type parsedOperation struct {
	kind transaction.Kind

	providerID     transaction.ProviderID
	externalID     transaction.ExternalTransactionID
	idempotencyKey transaction.IdempotencyKey
	payloadHash    transaction.PayloadHash

	playerID wallet.PlayerID
	walletID wallet.ID
	roundID  string
	gameID   string

	amount money.Money

	referenceExternalID transaction.ExternalTransactionID

	correlationID string
}

// Execute processa a operação.
func parseOperation(cmd ports.PlaceOperationCommand) (parsedOperation, error) {
	var parsed parsedOperation

	kind, err := transaction.ParseKind(cmd.Kind)
	if err != nil {
		return parsed, fmt.Errorf("%w: kind: %v", ports.ErrValidation, err)
	}
	// §6.3: OPENING é interno e deve ser rejeitado por HTTP/SQS. Erro de validação (e
	// não REJECTED) porque o schema também não aceita esse tipo em operações externas.
	if kind.IsInternal() {
		return parsed, fmt.Errorf("%w: kind OPENING is reserved for internal wallet opening", ports.ErrValidation)
	}

	providerID, err := transaction.NewProviderID(cmd.ProviderID)
	if err != nil {
		return parsed, fmt.Errorf("%w: providerId: %v", ports.ErrValidation, err)
	}
	externalID, err := transaction.NewExternalTransactionID(cmd.ExternalTransactionID)
	if err != nil {
		return parsed, fmt.Errorf("%w: externalTransactionId: %v", ports.ErrValidation, err)
	}
	idempotencyKey, err := transaction.NewIdempotencyKey(cmd.IdempotencyKey)
	if err != nil {
		// O header `Idempotency-Key` é obrigatório (§9).
		return parsed, fmt.Errorf("%w: idempotencyKey is required: %v", ports.ErrValidation, err)
	}
	playerID, err := wallet.NewPlayerID(cmd.PlayerID)
	if err != nil {
		return parsed, fmt.Errorf("%w: playerId: %v", ports.ErrValidation, err)
	}
	walletID, err := wallet.NewID(cmd.WalletID)
	if err != nil {
		return parsed, fmt.Errorf("%w: walletId: %v", ports.ErrValidation, err)
	}

	currency, err := money.NewCurrency(cmd.Currency)
	if err != nil {
		return parsed, fmt.Errorf("%w: money.currency: %v", ports.ErrValidation, err)
	}
	amount, err := money.Parse(cmd.Amount, currency)
	if err != nil {
		return parsed, fmt.Errorf("%w: money.amount: %v", ports.ErrValidation, err)
	}
	if err := validateAmountForKind(kind, amount); err != nil {
		return parsed, err
	}

	// Referência: obrigatória para reversões, proibida nos demais tipos (§7).
	var referenceExternalID transaction.ExternalTransactionID
	if kind.IsReversal() {
		referenceExternalID, err = transaction.NewExternalTransactionID(cmd.ReferenceExternalTransactionID)
		if err != nil {
			return parsed, fmt.Errorf("%w: referenceExternalTransactionId is required for %s: %v",
				ports.ErrValidation, kind, err)
		}
	} else if cmd.ReferenceExternalTransactionID != "" {
		return parsed, fmt.Errorf("%w: %s must not carry a reference", ports.ErrValidation, kind)
	}

	// Hash canônico (§9): dos campos já normalizados, excluindo a chave de idempotência
	// e metadados de transporte — HTTP e SQS produzem o mesmo hash para a operação.
	payloadHash, err := transaction.ComputePayloadHash(transaction.CanonicalPayloadFields{
		ProviderID:                     providerID,
		ExternalTransactionID:          externalID,
		PlayerID:                       playerID,
		WalletID:                       walletID,
		RoundID:                        cmd.RoundID,
		GameID:                         cmd.GameID,
		Kind:                           kind,
		Amount:                         amount,
		ReferenceExternalTransactionID: referenceExternalID,
	})
	if err != nil {
		return parsed, fmt.Errorf("%w: payload hash: %v", ports.ErrValidation, err)
	}

	parsed = parsedOperation{
		kind:                kind,
		providerID:          providerID,
		externalID:          externalID,
		idempotencyKey:      idempotencyKey,
		payloadHash:         payloadHash,
		playerID:            playerID,
		walletID:            walletID,
		roundID:             cmd.RoundID,
		gameID:              cmd.GameID,
		amount:              amount,
		referenceExternalID: referenceExternalID,
	}
	return parsed, nil
}

// validateAmountForKind aplica a política de VALOR ZERO por tipo (§7).
func validateAmountForKind(kind transaction.Kind, amount money.Money) error {
	if kind.AllowsZeroAmount() {
		// LOSS exige exatamente "0.00" — valor positivo aqui é erro de contrato.
		if kind == transaction.KindLoss && !amount.IsZero() {
			return fmt.Errorf("%w: LOSS requires amount 0.00, got %s", ports.ErrValidation, amount)
		}
		return nil
	}
	if !amount.IsPositive() {
		return fmt.Errorf("%w: %s requires a positive amount, got %s", ports.ErrValidation, kind, amount)
	}
	return nil
}

// executeInScope roda o fluxo completo DENTRO de uma transação.
