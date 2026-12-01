package transaction

import (
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (t *Transaction) ID() ID                    { return t.id }
func (t *Transaction) Origin() Origin            { return t.origin }
func (t *Transaction) Kind() Kind                { return t.kind }
func (t *Transaction) State() State              { return t.state }
func (t *Transaction) PlayerID() wallet.PlayerID { return t.playerID }
func (t *Transaction) WalletID() wallet.ID       { return t.walletID }
func (t *Transaction) Amount() money.Money       { return t.amount }
func (t *Transaction) ProviderID() ProviderID    { return t.providerID }
func (t *Transaction) ExternalTransactionID() ExternalTransactionID {
	return t.externalTransactionID
}
func (t *Transaction) IdempotencyKey() IdempotencyKey { return t.idempotencyKey }
func (t *Transaction) PayloadHash() PayloadHash       { return t.payloadHash }
func (t *Transaction) RoundID() string                { return t.roundID }
func (t *Transaction) GameID() string                 { return t.gameID }

// CorrelationID devolve o identificador de correlação do pedido original (§12).
func (t *Transaction) CorrelationID() string { return t.correlationID }
func (t *Transaction) ReferenceExternalTransactionID() ExternalTransactionID {
	return t.referenceExternalTransactionID
}
func (t *Transaction) ReferenceTransactionID() OptionalID { return t.referenceTransactionID }
func (t *Transaction) FailureCode() FailureCode           { return t.failureCode }
func (t *Transaction) ResultBalance() OptionalMoney       { return t.resultBalance }
func (t *Transaction) Attempts() int                      { return t.attempts }
func (t *Transaction) NextRetryAt() time.Time             { return t.nextRetryAt }
func (t *Transaction) CreatedAt() time.Time               { return t.createdAt }
func (t *Transaction) UpdatedAt() time.Time               { return t.updatedAt }
func (t *Transaction) ProcessedAt() time.Time             { return t.processedAt }

// IsTerminal informa se a transação chegou a um estado final (§6.3).
func (t *Transaction) IsTerminal() bool { return t.state.IsTerminal() }

// HasResolvedReference informa se a referência interna já foi vinculada.
func (t *Transaction) HasResolvedReference() bool { return t.referenceTransactionID.Valid }
