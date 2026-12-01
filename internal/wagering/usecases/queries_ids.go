package usecases

import (
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func walletIDFromString(raw string) (wallet.ID, error) {
	id, err := wallet.NewID(raw)
	if err != nil {
		return "", fmt.Errorf("%w: walletId: %v", ports.ErrValidation, err)
	}
	return id, nil
}

func transactionIDFromString(raw string) (transaction.ID, error) {
	id, err := transaction.NewID(raw)
	if err != nil {
		return "", fmt.Errorf("%w: transactionId: %v", ports.ErrValidation, err)
	}
	return id, nil
}

func providerIDFromString(raw string) (transaction.ProviderID, error) {
	id, err := transaction.NewProviderID(raw)
	if err != nil {
		return "", fmt.Errorf("%w: providerId: %v", ports.ErrValidation, err)
	}
	return id, nil
}

func externalTransactionIDFromString(raw string) (transaction.ExternalTransactionID, error) {
	id, err := transaction.NewExternalTransactionID(raw)
	if err != nil {
		return "", fmt.Errorf("%w: externalTransactionId: %v", ports.ErrValidation, err)
	}
	return id, nil
}
