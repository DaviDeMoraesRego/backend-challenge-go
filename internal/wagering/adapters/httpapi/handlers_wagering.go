package httpapi

import (
	"errors"
	"net/http"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

// -----------------------------------------------------------------------------
// POST /wagering/transactions
// -----------------------------------------------------------------------------

// handlePlaceOperation trata POST /wagering/transactions.
func (h *Handlers) handlePlaceOperation(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	// §9: o header é OBRIGATÓRIO. O servidor não substitui uma chave recebida por
	// outra calculada — por isso a ausência é ERRO, não um default silencioso.
	idempotencyKey := r.Header.Get("Idempotency-Key")
	if idempotencyKey == "" {
		writeJSONError(w, http.StatusBadRequest, "missing_idempotency_key",
			"the Idempotency-Key header is required")
		return
	}

	var request placeOperationRequest
	if err := decodeJSON(w, r, &request); err != nil {
		writeJSONError(w, http.StatusBadRequest, "invalid_body", err.Error())
		return
	}

	result, err := h.placeOperation.Execute(r.Context(), ports.PlaceOperationCommand{
		Principal:                      principal,
		ProviderID:                     request.ProviderID,
		ExternalTransactionID:          request.ExternalTransactionID,
		IdempotencyKey:                 idempotencyKey,
		PlayerID:                       request.PlayerID,
		WalletID:                       request.WalletID,
		RoundID:                        request.RoundID,
		GameID:                         request.GameID,
		Kind:                           request.Kind,
		Amount:                         request.Money.Amount,
		Currency:                       request.Money.Currency,
		ReferenceExternalTransactionID: request.ReferenceExternalTransactionID,
		CorrelationID:                  correlationIDFromContext(r.Context()),
	})
	if err != nil {
		if errors.Is(err, ports.ErrConflict) {
			h.collector.ObserveConflict()
		}
		writeOperationError(w, r, h.logger, err)
		return
	}

	// Métricas de negócio (§12): resultado por tipo e contagem de duplicatas.
	// Um replay NÃO reaplica nada — medir isso separadamente é o que mostra se a
	// idempotência está sendo exercitada de fato.
	h.collector.ObserveOperation(request.Kind, result.State.String())
	if result.IdempotentReplay {
		h.collector.ObserveReplay()
	}

	response := operationResponse{
		TransactionID:    result.TransactionID.String(),
		Status:           result.State.String(),
		FailureCode:      result.FailureCode.String(),
		IdempotentReplay: result.IdempotentReplay,
	}
	// Só devolvemos saldo quando ele foi observado de fato.
	if result.BalanceKnown {
		balance := result.Balance
		response.Balance = &balance
	}

	// 202 quando a operação está REGISTRADA e aguardando referência (§7); 200
	// quando o processamento já produziu um resultado definitivo.
	status := http.StatusOK
	if result.State == transaction.StatePendingReference {
		status = http.StatusAccepted
	}

	writeJSON(w, status, response)
}

// handleGetTransaction trata GET /wagering/transactions/{transactionId}.
func (h *Handlers) handleGetTransaction(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	result, err := h.getTransaction.Execute(r.Context(), ports.GetTransactionQuery{
		Principal:     principal,
		TransactionID: r.PathValue("transactionId"),
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, toTransactionResponse(result))
}

// handleGetTransactionByExternalID trata
// GET /providers/{providerId}/wagering/transactions/{externalTransactionId}.
func (h *Handlers) handleGetTransactionByExternalID(w http.ResponseWriter, r *http.Request) {
	principal, ok := principalFromContext(r.Context())
	if !ok {
		writeJSONError(w, http.StatusUnauthorized, "unauthenticated", "missing credentials")
		return
	}

	result, err := h.getByExternal.Execute(r.Context(), ports.GetTransactionByExternalIDQuery{
		Principal: principal,
		// O `providerId` vem da ROTA; a validação contra a identidade acontece
		// no caso de uso (§2) — a URL nunca é fonte de autoridade.
		ProviderID:            r.PathValue("providerId"),
		ExternalTransactionID: r.PathValue("externalTransactionId"),
	})
	if err != nil {
		writeOperationError(w, r, h.logger, err)
		return
	}

	writeJSON(w, http.StatusOK, toTransactionResponse(result))
}
