package usecases

import (
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func transactionView(tx *transaction.Transaction) ports.TransactionView {
	view := ports.TransactionView{
		TransactionID:         tx.ID(),
		ProviderID:            tx.ProviderID(),
		ExternalTransactionID: tx.ExternalTransactionID(),
		PlayerID:              tx.PlayerID(),
		WalletID:              tx.WalletID(),
		RoundID:               tx.RoundID(),
		GameID:                tx.GameID(),
		Kind:                  tx.Kind(),
		State:                 tx.State(),
		Amount:                tx.Amount(),
		ReferenceExternalID:   tx.ReferenceExternalTransactionID(),
		FailureCode:           tx.FailureCode(),
		Attempts:              tx.Attempts(),
		NextRetryAt:           tx.NextRetryAt(),
		CreatedAt:             tx.CreatedAt(),
		UpdatedAt:             tx.UpdatedAt(),
		ProcessedAt:           tx.ProcessedAt(),
	}
	if tx.FailureCode() != "" {
		view.Correctable = tx.FailureCode().IsCorrectable()
	}
	if result := tx.ResultBalance(); result.Valid {
		view.ResultBalance = result.Value
		view.HasResultBalance = true
	}
	return view
}

// Estes helpers garantem que o erro devolvido seja sempre ErrValidation — nunca um erro
// cru de domínio, que o adapter não saberia mapear para 400.
