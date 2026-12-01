// Testes white-box da transação (§13): máquina de estados par a par, regras dos cinco
// tipos externos (§7), política de valores zero, abertura interna (§9) e hash do
// payload (§9). O pacote é `transaction` para acessar símbolos não exportados.
package transaction

import (
	"strings"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

var txTime = time.Date(2026, time.September, 8, 12, 0, 0, 0, time.UTC)

const (
	txID         ID                    = "0192f298-345e-7e38-af88-e43f851a819d"
	txWalletID   wallet.ID             = "0192f291-27dd-7d3f-8071-5f8685deef37"
	txPlayerID   wallet.PlayerID       = "0192f28f-5dc0-7d58-bdb2-814ad6a0f4a1"
	txProviderID ProviderID            = "provider-a"
	txExternalID ExternalTransactionID = "transaction-123"
	txIdemKey    IdempotencyKey        = "provider-a:transaction-123"
	txRoundID                          = "round-987"
	txGameID                           = "fortune-chimp"
)

func mustMoney(t *testing.T, amount string, currency money.Currency) money.Money {
	t.Helper()
	m, err := money.Parse(amount, currency)
	if err != nil {
		t.Fatalf("money.Parse(%q) unexpected error: %v", amount, err)
	}
	return m
}

func mustHash(t *testing.T) PayloadHash {
	t.Helper()
	hash, err := NewPayloadHash(strings.Repeat("a", payloadHashHexLen))
	if err != nil {
		t.Fatalf("NewPayloadHash unexpected error: %v", err)
	}
	return hash
}

// mustExternal cria uma operação externa válida, permitindo customização.
func mustExternal(t *testing.T, kind Kind, amount string, mutate func(p *NewExternalParams)) *Transaction {
	t.Helper()

	params := NewExternalParams{
		ID:                    txID,
		Kind:                  kind,
		PlayerID:              txPlayerID,
		WalletID:              txWalletID,
		Amount:                mustMoney(t, amount, money.BRL),
		ProviderID:            txProviderID,
		ExternalTransactionID: txExternalID,
		IdempotencyKey:        txIdemKey,
		PayloadHash:           mustHash(t),
		RoundID:               txRoundID,
		GameID:                txGameID,
		Now:                   txTime,
	}
	if kind.IsReversal() {
		params.ReferenceExternalTransactionID = ExternalTransactionID("transaction-000")
	}
	if mutate != nil {
		mutate(&params)
	}

	tx, err := NewExternal(params)
	if err != nil {
		t.Fatalf("NewExternal(%s) unexpected error: %v", kind, err)
	}
	return tx
}

// TestParseKind cobre o vocabulário de tipos.
