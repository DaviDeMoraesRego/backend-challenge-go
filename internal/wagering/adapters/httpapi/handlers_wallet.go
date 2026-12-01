package httpapi

import (
	"net/http"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// -----------------------------------------------------------------------------
// POST /wallets
// -----------------------------------------------------------------------------

// handleOpenWallet trata POST /wallets.
//
// Os métodos levam o prefixo `handle`: em Go, campo e método compartilham o espaço de
// nomes do tipo, então `handleX` evita o erro "field and method with the same name".
func (h *Handlers) handleOpenWallet(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	var request openWalletRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}

	result, err := h.openWallet.Execute(r.Context(), ports.OpenWalletCommand{
		Principal:       principal,
		PlayerID:        request.PlayerID,
		InitialAmount:   request.InitialBalance.Amount,
		InitialCurrency: request.InitialBalance.Currency,
		CorrelationID:   correlationIDFromContext(r.Context()),
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	writeJSON(w, http.StatusCreated, walletResponse{
		WalletID: result.WalletID.String(),
		PlayerID: result.PlayerID.String(),
		Balance:  result.Balance,
		Version:  result.Version,
	})
}
