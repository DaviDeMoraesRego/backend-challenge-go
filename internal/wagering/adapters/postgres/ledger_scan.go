package postgres

import (
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/ledger"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func scanLedgerEntry(row scannable) (*ledger.Entry, error) {
	var (
		id                 int64
		walletIDRaw        string
		transactionIDRaw   string
		directionRaw       string
		amountMinor        int64
		balanceBeforeMinor int64
		balanceAfterMinor  int64
		createdAt          time.Time
		currencyRaw        string
	)

	if err := row.Scan(&id, &walletIDRaw, &transactionIDRaw, &directionRaw,
		&amountMinor, &balanceBeforeMinor, &balanceAfterMinor, &createdAt, &currencyRaw); err != nil {
		return nil, database.MapError(err)
	}

	currency := money.Currency(currencyRaw)
	amount, err := money.New(amountMinor, currency)
	if err != nil {
		return nil, err
	}
	balanceBefore, err := money.New(balanceBeforeMinor, currency)
	if err != nil {
		return nil, err
	}
	balanceAfter, err := money.New(balanceAfterMinor, currency)
	if err != nil {
		return nil, err
	}

	walletID, err := wallet.NewID(walletIDRaw)
	if err != nil {
		return nil, err
	}
	transactionID, err := transaction.NewID(transactionIDRaw)
	if err != nil {
		return nil, err
	}

	// Rehydrate revalida a invariante do §6.4: balanceAfter == balanceBefore ± amount.
	return ledger.Rehydrate(ledger.RehydrateParams{
		ID:            id,
		WalletID:      walletID,
		TransactionID: transactionID,
		Direction:     wallet.Direction(directionRaw),
		Amount:        amount,
		BalanceBefore: balanceBefore,
		BalanceAfter:  balanceAfter,
		CreatedAt:     createdAt,
	})
}
