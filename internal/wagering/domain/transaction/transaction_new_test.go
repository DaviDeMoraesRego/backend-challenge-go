package transaction

import (
	"errors"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func TestNewExternal_Valid(t *testing.T) {
	t.Run("bet_inicial_pending", func(t *testing.T) {
		tx := mustExternal(t, KindBet, "25.00", nil)

		if tx.State() != StatePending {
			t.Errorf("State() = %q, want %q", tx.State(), StatePending)
		}
		if tx.Origin() != OriginExternal {
			t.Errorf("Origin() = %q, want %q", tx.Origin(), OriginExternal)
		}
		if tx.Attempts() != 0 {
			t.Errorf("Attempts() = %d, want 0", tx.Attempts())
		}
		if tx.IsTerminal() {
			t.Errorf("IsTerminal() = true, want false")
		}
		if tx.HasResolvedReference() {
			t.Errorf("HasResolvedReference() = true, want false")
		}
	})

	t.Run("loss_com_valor_zero", func(t *testing.T) {
		// §7: LOSS exige exatamente "0.00" e não movimenta a carteira.
		tx := mustExternal(t, KindLoss, "0.00", nil)

		if !tx.Amount().IsZero() {
			t.Errorf("Amount() = %s, want 0.00", tx.Amount())
		}
		if tx.Kind().MovesWallet() {
			t.Errorf("LOSS nao deve mover a carteira")
		}
	})
}

// TestNewExternal_Invalid cobre todas as rejeições de criação.
func TestNewExternal_Invalid(t *testing.T) {
	cases := []struct {
		name   string
		kind   Kind
		amount string
		mutate func(p *NewExternalParams)
		want   error
	}{
		{
			name: "opening_por_canal_externo",
			kind: KindOpening, amount: "25.00",
			want: ErrOpeningNotAllowedExternally,
		},
		{
			name: "loss_com_valor_positivo",
			kind: KindLoss, amount: "25.00",
			want: ErrLossAmountNotZero,
		},
		{
			name: "bet_com_valor_zero",
			kind: KindBet, amount: "0.00",
			want: ErrInvalidAmount,
		},
		{
			name: "refund_sem_referencia",
			kind: KindRefund, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ReferenceExternalTransactionID = "" },
			want:   ErrMissingReference,
		},
		{
			name: "rollback_sem_referencia",
			kind: KindRollback, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ReferenceExternalTransactionID = "" },
			want:   ErrMissingReference,
		},
		{
			name: "bet_com_referencia_indevida",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ReferenceExternalTransactionID = "transaction-999" },
			want:   ErrUnexpectedReference,
		},
		{
			name: "sem_provider",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ProviderID = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_external_id",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ExternalTransactionID = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_idempotency_key",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.IdempotencyKey = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_payload_hash",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.PayloadHash = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_round_id",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.RoundID = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_game_id",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.GameID = "" },
			want:   ErrMissingExternalMetadata,
		},
		{
			name: "sem_timestamp",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.Now = time.Time{} },
			want:   ErrInvalidTimestamp,
		},
		{
			name: "sem_moeda_no_valor",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.Amount = money.Money{} },
			want:   money.ErrUninitialized,
		},
		{
			name: "tipo_invalido",
			kind: Kind("NOPE"), amount: "25.00",
			want: ErrInvalidKind,
		},
		{
			name: "id_vazio",
			kind: KindBet, amount: "25.00",
			mutate: func(p *NewExternalParams) { p.ID = "" },
			want:   ErrInvalidID,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := NewExternalParams{
				ID:                    txID,
				Kind:                  tc.kind,
				PlayerID:              txPlayerID,
				WalletID:              txWalletID,
				Amount:                mustMoney(t, tc.amount, money.BRL),
				ProviderID:            txProviderID,
				ExternalTransactionID: txExternalID,
				IdempotencyKey:        txIdemKey,
				PayloadHash:           mustHash(t),
				RoundID:               txRoundID,
				GameID:                txGameID,
				Now:                   txTime,
			}
			if tc.kind.IsReversal() {
				params.ReferenceExternalTransactionID = ExternalTransactionID("transaction-000")
			}
			if tc.mutate != nil {
				tc.mutate(&params)
			}

			_, err := NewExternal(params)
			if err == nil {
				t.Fatalf("NewExternal expected error, got nil")
			}
			if !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want sentinel %v", err, tc.want)
			}
		})
	}
}

// TestNewOpening cobre a abertura interna (§9).
func TestNewOpening(t *testing.T) {
	t.Run("abertura_positiva_ja_processada", func(t *testing.T) {
		tx, err := NewOpening(NewOpeningParams{
			ID:       txID,
			PlayerID: txPlayerID,
			WalletID: txWalletID,
			Amount:   mustMoney(t, "1000.00", money.BRL),
			Now:      txTime,
		})
		if err != nil {
			t.Fatalf("NewOpening unexpected error: %v", err)
		}

		// §9: OPENING nasce em PROCESSED (não há etapa assíncrona na abertura).
		if tx.State() != StateProcessed {
			t.Errorf("State() = %q, want %q", tx.State(), StateProcessed)
		}
		if tx.Origin() != OriginInternal {
			t.Errorf("Origin() = %q, want %q", tx.Origin(), OriginInternal)
		}
		if tx.Kind() != KindOpening {
			t.Errorf("Kind() = %q, want %q", tx.Kind(), KindOpening)
		}
		// §6.3: abertura interna NÃO carrega metadados externos.
		if tx.ProviderID() != "" || tx.ExternalTransactionID() != "" ||
			tx.IdempotencyKey() != "" || tx.RoundID() != "" || tx.GameID() != "" {
			t.Errorf("abertura interna nao deve carregar metadados externos")
		}
		// O resultado financeiro devolvido é o próprio valor creditado.
		if result := tx.ResultBalance(); !result.Valid || result.Value.String() != "1000.00" {
			t.Errorf("ResultBalance() = %+v, want 1000.00", result)
		}
		if tx.ProcessedAt().IsZero() {
			t.Errorf("ProcessedAt() = zero, want set")
		}
	})

	t.Run("abertura_zero_e_rejeitada", func(t *testing.T) {
		// §9: saldo inicial zero NÃO cria OPENING. O construtor recusa.
		_, err := NewOpening(NewOpeningParams{
			ID:       txID,
			PlayerID: txPlayerID,
			WalletID: txWalletID,
			Amount:   mustMoney(t, "0.00", money.BRL),
			Now:      txTime,
		})
		if !errors.Is(err, ErrOpeningRequiresPositiveAmount) {
			t.Errorf("error = %v, want ErrOpeningRequiresPositiveAmount", err)
		}
	})
}

// TestTransitions cobre os métodos explícitos de transição.
