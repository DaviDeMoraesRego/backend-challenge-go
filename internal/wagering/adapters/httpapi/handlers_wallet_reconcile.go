package httpapi

import (
	"log/slog"
	"net/http"

	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

// -----------------------------------------------------------------------------
// POST /wallets/{walletId}/reconciliation
// -----------------------------------------------------------------------------

// handleReconcileWallet trata POST /wallets/{walletId}/reconciliation.
func (h *Handlers) handleReconcileWallet(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	result, err := h.reconcile.Execute(r.Context(), walletports.ReconcileWalletQuery{
		Principal: principal,
		WalletID:  r.PathValue("walletId"),
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	// Divergência é reportada (resposta + log) e nunca corrigida aqui (§9). É o
	// sintoma mais grave do serviço: saldo armazenado != ledger. Vira métrica E log de
	// erro, para disparar alerta (§12).
	if !result.Consistent {
		h.collector.ObserveReconciliationDivergence()

		h.logger.Error("divergencia de reconciliacao",
			slog.String("wallet_id", result.WalletID.String()),
			slog.String("stored_balance", result.StoredBalance.String()),
			slog.String("calculated_balance", result.CalculatedBalance.String()),
			slog.String("difference", result.Difference.String()),
			slog.Int("checked_entries", result.CheckedEntries),
			slog.String("correlation_id", correlationIDFromContext(r.Context())),
		)
	}

	writeJSON(w, http.StatusOK, reconciliationResponse{
		WalletID:          result.WalletID.String(),
		StoredBalance:     result.StoredBalance,
		CalculatedBalance: result.CalculatedBalance,
		Difference:        result.Difference,
		Consistent:        result.Consistent,
		CheckedEntries:    result.CheckedEntries,
	})
}

// decodeJSON exige campos conhecidos (um typo silencioso mudaria o hash de
// idempotência), corpo dentro do limite e um único objeto JSON.
