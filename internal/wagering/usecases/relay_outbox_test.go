package usecases

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRelayOutbox_PublishesAndConfirms(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")
	h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	// Abertura (2 eventos) + aposta (2 eventos) = 4 pendentes.
	total := len(h.store.outbox)
	if total != 4 {
		t.Fatalf("eventos na outbox = %d, want 4", total)
	}

	result, err := h.relay.Execute(context.Background())
	if err != nil {
		t.Fatalf("relay.Execute unexpected error: %v", err)
	}

	if result.Claimed != total || result.Published != total {
		t.Errorf("Claimed/Published = %d/%d, want %d/%d", result.Claimed, result.Published, total, total)
	}
	if got := h.publisher.count(); got != total {
		t.Errorf("publicados no broker = %d, want %d", got, total)
	}

	// Segunda rodada: nada pendente (publicação é idempotente por estado).
	second, err := h.relay.Execute(context.Background())
	if err != nil {
		t.Fatalf("segunda rodada unexpected error: %v", err)
	}
	if second.Claimed != 0 {
		t.Errorf("Claimed na segunda rodada = %d, want 0", second.Claimed)
	}
}

// TestRelayOutbox_ReschedulesAndPreservesEventID: retry com backoff e republicação que
// preserva o eventId (§11).
func TestRelayOutbox_ReschedulesAndPreservesEventID(t *testing.T) {
	h := newHarness(t)
	w := h.seedWallet(t, "100.00")
	h.placeOK(t, h.operation(t, w.WalletID, "BET", "25.00", "tx-1"))

	// Falha a PRIMEIRA publicação (a ordem dos eventos vem da ordem de inserção).
	h.publisher.failNext = errors.New("broker indisponivel")

	result, err := h.relay.Execute(context.Background())
	if err != nil {
		t.Fatalf("relay.Execute unexpected error: %v", err)
	}
	if result.Published != len(h.store.outbox)-1 {
		t.Errorf("Published = %d, want %d", result.Published, len(h.store.outbox)-1)
	}
	if result.Rescheduled != 1 {
		t.Fatalf("Rescheduled = %d, want 1", result.Rescheduled)
	}

	// Identifica o evento reagendado.
	var rescheduledID string
	for _, record := range h.store.outbox {
		if record.Attempts > 0 {
			rescheduledID = record.EventID
		}
	}
	if rescheduledID == "" {
		t.Fatalf("nenhum evento foi reagendado")
	}

	// Avança o relógio para vencer o backoff e roda de novo.
	h.clock.advance(time.Hour)
	if _, err := h.relay.Execute(context.Background()); err != nil {
		t.Fatalf("segunda rodada unexpected error: %v", err)
	}

	// O MESMO eventId foi republicado (§11).
	found := false
	for _, published := range h.publisher.published {
		if published.EventID == rescheduledID {
			found = true
		}
	}
	if !found {
		t.Errorf("eventId %q nao foi republicado — republicacao DEVE preservar o eventId", rescheduledID)
	}
}

// TestRelayOutbox_GivesUpAfterMaxAttempts: no teto o evento para de ser tentado, mas não
// é apagado (permanece auditável).
func TestRelayOutbox_GivesUpAfterMaxAttempts(t *testing.T) {
	h := newHarness(t)
	h.seedWallet(t, "100.00") // 2 eventos de abertura

	// MaxAttempts = 3 no harness: falha três rodadas seguidas.
	for i := 0; i < 3; i++ {
		h.publisher.failNext = errors.New("broker fora")
		if _, err := h.relay.Execute(context.Background()); err != nil {
			t.Fatalf("rodada %d unexpected error: %v", i, err)
		}
		// Empurra o evento de volta para "vencido" a cada rodada, simulando a
		// passagem do tempo do backoff.
		h.clock.advance(48 * time.Hour)
	}

	// Um dos eventos atingiu o teto.
	var exhausted bool
	for _, record := range h.store.outbox {
		if record.Attempts >= 3 && record.PublishedAt.IsZero() {
			exhausted = true
		}
	}
	if !exhausted {
		t.Errorf("nenhum evento atingiu o teto de tentativas")
	}
	// A tabela continua com TODOS os eventos: nada é descartado (§11 pede
	// retry com backoff, e o descarte deixaria o incidente invisível).
	if len(h.store.outbox) != 2 {
		t.Errorf("eventos na outbox = %d, want 2 (nada pode ser apagado)", len(h.store.outbox))
	}

	// O evento desistido não é mais reivindicado, mesmo após o relógio avançar.
	h.clock.advance(72 * time.Hour)
	after, err := h.relay.Execute(context.Background())
	if err != nil {
		t.Fatalf("rodada apos o teto unexpected error: %v", err)
	}
	if after.Claimed != 0 {
		t.Errorf("Claimed apos o teto = %d, want 0 (dead-letter nao pode ser republicado)", after.Claimed)
	}
}
