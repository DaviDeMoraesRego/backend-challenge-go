package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
)

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	const maxBodyBytes = 1 << 20 // MaxBytesReader erra em vez de truncar em silêncio

	body := http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			return fmt.Errorf("request body exceeds %d bytes", maxBodyBytes)
		}
		if errors.Is(err, io.EOF) {
			return errors.New("request body is empty")
		}
		return err
	}

	// Segundo Decode deve bater em io.EOF: garante um único objeto.
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("request body must contain a single JSON object")
	}
	return nil
}

// encodeCursor converte o id do próximo lançamento em cursor opaco (base64 do inteiro):
// o cliente não infere a estrutura nem adivinha cursores. Cursor zero vira string vazia.
func encodeCursor(id int64) string {
	if id <= 0 {
		return ""
	}
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.FormatInt(id, 10)))
}

func decodeCursor(cursor string) (int64, error) {
	if cursor == "" {
		return 0, nil // primeira página
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err != nil {
		return 0, errors.New("cursor is malformed")
	}
	id, err := strconv.ParseInt(string(decoded), 10, 64)
	if err != nil || id < 0 {
		return 0, errors.New("cursor is malformed")
	}
	return id, nil
}

// toTransactionResponse projeta a view da aplicação para o JSON do §9.
func toTransactionResponse(view ports.TransactionView) transactionResponse {
	response := transactionResponse{
		TransactionID:                  view.TransactionID.String(),
		ProviderID:                     view.ProviderID.String(),
		ExternalTransactionID:          view.ExternalTransactionID.String(),
		PlayerID:                       view.PlayerID.String(),
		WalletID:                       view.WalletID.String(),
		RoundID:                        view.RoundID,
		GameID:                         view.GameID,
		Kind:                           view.Kind.String(),
		Status:                         view.State.String(),
		Money:                          view.Amount,
		ReferenceExternalTransactionID: view.ReferenceExternalID.String(),
		FailureCode:                    view.FailureCode.String(),
		Correctable:                    view.Correctable,
		Attempts:                       view.Attempts,
		CreatedAt:                      view.CreatedAt,
		UpdatedAt:                      view.UpdatedAt,
	}

	if !view.NextRetryAt.IsZero() {
		next := view.NextRetryAt
		response.NextRetryAt = &next
	}
	if !view.ProcessedAt.IsZero() {
		processed := view.ProcessedAt
		response.ProcessedAt = &processed
	}
	if view.HasResultBalance {
		balance := view.ResultBalance
		response.Balance = &balance
	}

	return response
}
