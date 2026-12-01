package postgres

import (
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

type transactionRow struct {
	id                     string
	origin                 string
	kind                   string
	state                  string
	playerID               string
	walletID               string
	currency               string
	amountMinor            int64
	providerID             *string
	externalTransactionID  *string
	idempotencyKey         *string
	payloadHash            *string
	roundID                *string
	gameID                 *string
	referenceExternalID    *string
	referenceTransactionID *string
	correlationID          *string
	failureCode            *string
	resultBalanceMinor     *int64
	attempts               int32
	nextRetryAt            *time.Time
	createdAt              time.Time
	updatedAt              time.Time
	processedAt            *time.Time
}

func scanTransaction(row scannable) (*transaction.Transaction, error) {
	var r transactionRow

	if err := row.Scan(
		&r.id, &r.origin, &r.kind, &r.state,
		&r.playerID, &r.walletID, &r.currency, &r.amountMinor,
		&r.providerID, &r.externalTransactionID, &r.idempotencyKey, &r.payloadHash, &r.roundID, &r.gameID,
		&r.referenceExternalID, &r.referenceTransactionID, &r.correlationID,
		&r.failureCode, &r.resultBalanceMinor, &r.attempts, &r.nextRetryAt,
		&r.createdAt, &r.updatedAt, &r.processedAt,
	); err != nil {
		return nil, database.MapError(err)
	}

	return r.toDomain()
}

// toDomain traduz a linha para o agregado, REVALIDANDO o estado (§6).
func (r transactionRow) toDomain() (*transaction.Transaction, error) {
	amount, err := money.New(r.amountMinor, money.Currency(r.currency))
	if err != nil {
		return nil, err
	}
	id, err := transaction.NewID(r.id)
	if err != nil {
		return nil, err
	}
	playerID, err := wallet.NewPlayerID(r.playerID)
	if err != nil {
		return nil, err
	}
	walletID, err := wallet.NewID(r.walletID)
	if err != nil {
		return nil, err
	}

	// Saldo observado: presente apenas quando aplicável (§6.3, "quando aplicável").
	resultBalance := transaction.NoMoney()
	if r.resultBalanceMinor != nil {
		observed, err := money.New(*r.resultBalanceMinor, money.Currency(r.currency))
		if err != nil {
			return nil, err
		}
		resultBalance = transaction.SomeMoney(observed)
	}

	// Referência interna resolvida: só existe em reversões já vinculadas.
	referenceTransactionID := transaction.NoID()
	if r.referenceTransactionID != nil {
		referenceID, err := transaction.NewID(*r.referenceTransactionID)
		if err != nil {
			return nil, err
		}
		referenceTransactionID = transaction.SomeID(referenceID)
	}

	return transaction.Rehydrate(transaction.RehydrateParams{
		ID:                             id,
		Origin:                         transaction.Origin(r.origin),
		Kind:                           transaction.Kind(r.kind),
		State:                          transaction.State(r.state),
		PlayerID:                       playerID,
		WalletID:                       walletID,
		Amount:                         amount,
		ProviderID:                     transaction.ProviderID(derefString(r.providerID)),
		ExternalTransactionID:          transaction.ExternalTransactionID(derefString(r.externalTransactionID)),
		IdempotencyKey:                 transaction.IdempotencyKey(derefString(r.idempotencyKey)),
		PayloadHash:                    transaction.PayloadHash(derefString(r.payloadHash)),
		RoundID:                        derefString(r.roundID),
		GameID:                         derefString(r.gameID),
		CorrelationID:                  derefString(r.correlationID),
		ReferenceExternalTransactionID: transaction.ExternalTransactionID(derefString(r.referenceExternalID)),
		ReferenceTransactionID:         referenceTransactionID,
		FailureCode:                    transaction.FailureCode(derefString(r.failureCode)),
		ResultBalance:                  resultBalance,
		Attempts:                       int(r.attempts),
		NextRetryAt:                    derefTime(r.nextRetryAt),
		CreatedAt:                      r.createdAt,
		UpdatedAt:                      r.updatedAt,
		ProcessedAt:                    derefTime(r.processedAt),
	})
}

// scannable é satisfeita por pgx.Row e pgx.Rows: reusa os scans em linha única e múltipla.
type scannable interface {
	Scan(dest ...any) error
}

// nullString devolve nil (SQL NULL) para string vazia.
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// nullTime devolve nil para o instante zero (o domínio usa time.Time{} como "ausente").
func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}

// nullUUID devolve nil quando o OptionalID está ausente.
func nullUUID(id transaction.OptionalID) any {
	if !id.Valid {
		return nil
	}
	return id.Value.String()
}

// nullAmount devolve nil quando não há saldo observado.
func nullAmount(m transaction.OptionalMoney) any {
	if !m.Valid {
		return nil
	}
	return m.Value.AmountMinor()
}

// derefString lê um *string possivelmente nil.
func derefString(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

// derefTime lê um *time.Time possivelmente nil, devolvendo o zero do Go.
func derefTime(p *time.Time) time.Time {
	if p == nil {
		return time.Time{}
	}
	return *p
}
