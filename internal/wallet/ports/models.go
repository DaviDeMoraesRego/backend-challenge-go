package ports

import (
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// GetWalletQuery busca uma carteira por ID.
type GetWalletQuery struct {
	Principal Principal
	WalletID  string
}

// WalletView é a projeção devolvida ao cliente (§9).
type WalletView struct {
	WalletID wallet.ID
	PlayerID wallet.PlayerID
	Balance  money.Money
	Version  int64
}

// GetLedgerQuery pede uma página do extrato. `Cursor` é o `id` do último lançamento
// recebido (opaco para o cliente, §9).
type GetLedgerQuery struct {
	Principal Principal
	WalletID  string
	Cursor    int64 // 0 = primeira página
	Limit     int
}

// LedgerEntryView é um lançamento projetado para o cliente (§6.4/§9).
type LedgerEntryView struct {
	ID            int64
	TransactionID transaction.ID
	Direction     wallet.Direction
	Amount        money.Money
	BalanceBefore money.Money
	BalanceAfter  money.Money
	CreatedAt     time.Time
}

// LedgerPage é uma página do extrato com o cursor da próxima página.
type LedgerPage struct {
	Entries    []LedgerEntryView
	NextCursor int64 // 0 = não há mais páginas
}

// ReconcileWalletQuery pede a reconciliação de uma carteira.
type ReconcileWalletQuery struct {
	Principal Principal
	WalletID  string
}

// ReconcileWalletResult é o relatório de reconciliação (§9). `Difference` é
// storedBalance - calculatedBalance; a reconciliação não altera o saldo.
type ReconcileWalletResult struct {
	WalletID          wallet.ID
	StoredBalance     money.Money
	CalculatedBalance money.Money
	Difference        money.Money
	Consistent        bool
	CheckedEntries    int
}
