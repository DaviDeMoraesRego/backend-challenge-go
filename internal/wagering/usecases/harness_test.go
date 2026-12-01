package usecases

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

// -----------------------------------------------------------------------------
// Harness
// -----------------------------------------------------------------------------

// harness reúne as dependências fakes e os casos de uso já montados.
//
// Sem ele, cada teste repetiria dez linhas de construção — e um teste difícil de
// escrever é um teste que ninguém escreve.
type harness struct {
	store     *fakeStore
	clock     *fakeClock
	ids       *fakeIDs
	publisher *fakeEventPublisher

	openWallet *OpenWalletService
	place      *PlaceWagerOperationService
	resolver   *ResolvePendingReferencesService
	relay      *RelayOutboxService

	// Reads
	getWallet      *GetWalletService
	getLedger      *GetWalletLedgerService
	getTransaction *GetWagerTransactionService
	getByExternal  *GetWagerTransactionByExternalIDService
	reconcile      *ReconcileWalletService
}

func newHarness(t *testing.T) *harness {
	t.Helper()

	store := newFakeStore()
	clock := &fakeClock{now: time.Date(2026, time.September, 8, 12, 0, 0, 0, time.UTC)}
	ids := &fakeIDs{prefix: "id"}
	uow := &fakeUnitOfWork{store: store}
	publisher := &fakeEventPublisher{}

	return &harness{
		store:      store,
		clock:      clock,
		ids:        ids,
		publisher:  publisher,
		openWallet: NewOpenWalletService(uow, clock, ids),
		place: NewPlaceWagerOperationService(uow, clock, ids, PlaceWagerOperationConfig{
			PendingReferenceBaseBackoff: time.Second,
		}),
		resolver: NewResolvePendingReferencesService(uow, clock, ids, ResolvePendingReferencesConfig{
			BaseBackoff: time.Second,
			MaxAttempts: 3,
		}),
		relay: NewRelayOutboxService(uow, publisher, clock, RelayOutboxConfig{
			BatchSize:   50,
			Lease:       time.Second,
			BaseBackoff: time.Second,
			MaxAttempts: 3,
		}),
		getWallet:      NewGetWalletService(uow),
		getLedger:      NewGetWalletLedgerService(uow),
		getTransaction: NewGetWagerTransactionService(uow),
		getByExternal:  NewGetWagerTransactionByExternalIDService(uow),
		reconcile:      NewReconcileWalletService(uow),
	}
}

// internalPrincipal é a identidade do serviço interno (§2).
func internalPrincipal() ports.Principal {
	return ports.Principal{Scope: ports.ScopeInternal}
}

// providerPrincipal é a identidade de um provedor autenticado (§2).
func providerPrincipal(providerID string) ports.Principal {
	return ports.Principal{Scope: ports.ScopeProvider, ProviderID: providerID}
}

const (
	testProviderA = "provider-a"
	testProviderB = "provider-b"
	testPlayerID  = "0192f28f-5dc0-7d58-bdb2-814ad6a0f4a1"
)

// seedWallet abre uma carteira pelo CAMINHO REAL (o caso de uso de abertura),
// e não inserindo direto no mapa: assim os testes cobrem também os eventos e o
// lançamento de abertura.
func (h *harness) seedWallet(t *testing.T, initialAmount string) ports.OpenWalletResult {
	t.Helper()

	result, err := h.openWallet.Execute(context.Background(), ports.OpenWalletCommand{
		Principal:       internalPrincipal(),
		PlayerID:        testPlayerID,
		InitialAmount:   initialAmount,
		InitialCurrency: "BRL",
		CorrelationID:   "corr-seed",
	})
	if err != nil {
		t.Fatalf("seedWallet(%s) unexpected error: %v", initialAmount, err)
	}
	return result
}

// operation monta um comando de operação com valores padrão sensatos.
func (h *harness) operation(t *testing.T, walletID wallet.ID, kind, amount, externalID string) ports.PlaceOperationCommand {
	t.Helper()
	return ports.PlaceOperationCommand{
		Principal:             providerPrincipal(testProviderA),
		ProviderID:            testProviderA,
		ExternalTransactionID: externalID,
		IdempotencyKey:        testProviderA + ":" + externalID,
		PlayerID:              testPlayerID,
		WalletID:              walletID.String(),
		RoundID:               "round-987",
		GameID:                "fortune-chimp",
		Kind:                  kind,
		Amount:                amount,
		Currency:              "BRL",
		CorrelationID:         "corr-" + externalID,
	}
}

// ledgerCount devolve quantos lançamentos a carteira possui.
func (h *harness) ledgerCount(t *testing.T, walletID wallet.ID) int {
	t.Helper()
	count, err := (&fakeLedgerRepository{store: h.store}).CountByWallet(context.Background(), walletID)
	if err != nil {
		t.Fatalf("CountByWallet unexpected error: %v", err)
	}
	return count
}

// balanceOf lê o saldo direto do fake (para asserções curtas).
func (h *harness) balanceOf(t *testing.T, walletID wallet.ID) string {
	t.Helper()
	w, err := (&fakeWalletRepository{store: h.store}).FindByID(context.Background(), walletID)
	if err != nil {
		t.Fatalf("FindByID unexpected error: %v", err)
	}
	return w.Balance().String()
}

// outboxByType filtra os eventos gravados por tipo (para asserções de evento).
func (h *harness) outboxByType(eventType string) []ports.OutboxRecord {
	var found []ports.OutboxRecord
	for _, record := range h.store.outbox {
		if record.EventType == eventType {
			found = append(found, record)
		}
	}
	return found
}

// payloadContains é um atalho para inspecionar o JSON do evento gravado.
func payloadContains(t *testing.T, record ports.OutboxRecord, fragment string) {
	t.Helper()
	if !strings.Contains(string(record.Payload), fragment) {
		t.Errorf("payload do evento %s nao contem %q:\n%s", record.EventType, fragment, record.Payload)
	}
}
