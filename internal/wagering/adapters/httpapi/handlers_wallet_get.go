package httpapi

import (
	"net/http"

	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

// -----------------------------------------------------------------------------
// Leitura
// -----------------------------------------------------------------------------

// handleGetWallet trata GET /wallets/{walletId}.
func (h *Handlers) handleGetWallet(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	result, err := h.getWallet.Execute(r.Context(), walletports.GetWalletQuery{
		Principal: principal,
		WalletID:  r.PathValue("walletId"),
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, walletResponse{
		WalletID: result.WalletID.String(),
		PlayerID: result.PlayerID.String(),
		Balance:  result.Balance,
		Version:  result.Version,
	})
}

// handleGetLedger trata GET /wallets/{walletId}/ledger.
