package ports

import "context"

// GetWallet consulta uma carteira (§9: GET /wallets/:walletId).
type GetWallet interface {
	Execute(ctx context.Context, query GetWalletQuery) (WalletView, error)
}

// GetWalletLedger consulta o extrato paginado (§9:
// GET /wallets/:walletId/ledger?cursor=...&limit=50).
type GetWalletLedger interface {
	Execute(ctx context.Context, query GetLedgerQuery) (LedgerPage, error)
}

// ReconcileWallet confronta saldo armazenado com o reconstruído do ledger (§9).
// É read-only: divergências vão para resposta, logs e métrica, sem corrigir o saldo.
type ReconcileWallet interface {
	Execute(ctx context.Context, query ReconcileWalletQuery) (ReconcileWalletResult, error)
}
