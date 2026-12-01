package httpapi

import (
	"net/http"
	"strconv"

	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

func (h *Handlers) handleGetLedger(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	// O cursor chega como texto opaco e é decodificado aqui: o cliente nunca vê o
	// número, o que permite mudar a estratégia de paginação sem quebrar contrato.
	cursor, err := decodeCursor(r.URL.Query().Get("cursor"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_cursor", err.Error())
		return
	}

	limit := 0
	if raw := r.URL.Query().Get("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed < 0 {
			writeJSONError(w, http.StatusBadRequest, "invalid_limit", "limit must be a non-negative integer")
			return
		}
		limit = parsed
	}

	page, err := h.getLedger.Execute(r.Context(), walletports.GetLedgerQuery{
		Principal: principal,
		WalletID:  r.PathValue("walletId"),
		Cursor:    cursor,
		Limit:     limit,
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	entries := make([]ledgerEntryResponse, 0, len(page.Entries))
	for _, entry := range page.Entries {
		entries = append(entries, ledgerEntryResponse{
			ID:            entry.ID,
			TransactionID: entry.TransactionID.String(),
			Direction:     entry.Direction.String(),
			Amount:        entry.Amount,
			BalanceBefore: entry.BalanceBefore,
			BalanceAfter:  entry.BalanceAfter,
			CreatedAt:     entry.CreatedAt,
		})
	}

	writeJSON(w, http.StatusOK, ledgerResponse{
		Entries:    entries,
		NextCursor: encodeCursor(page.NextCursor),
	})
}
