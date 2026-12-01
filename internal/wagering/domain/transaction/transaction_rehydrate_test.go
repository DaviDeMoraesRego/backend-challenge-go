package transaction

import (
	"errors"
	"testing"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func TestRehydrate(t *testing.T) {
	base := RehydrateParams{
		ID:                     txID,
		Origin:                 OriginExternal,
		Kind:                   KindBet,
		State:                  StatePending,
		PlayerID:               txPlayerID,
		WalletID:               txWalletID,
		Amount:                 mustMoney(t, "25.00", money.BRL),
		ProviderID:             txProviderID,
		ExternalTransactionID:  txExternalID,
		IdempotencyKey:         txIdemKey,
		PayloadHash:            mustHash(t),
		RoundID:                txRoundID,
		GameID:                 txGameID,
		ReferenceTransactionID: NoID(),
		ResultBalance:          NoMoney(),
		CreatedAt:              txTime,
		UpdatedAt:              txTime,
	}

	t.Run("estado_preservado_sem_transicao", func(t *testing.T) {
		// Reidrata uma transação já REJECTED; se a reidratação reaplicasse algo, o estado mudaria.
		params := base
		params.State = StateRejected
		params.FailureCode = FailureBetInsufficientFunds
		params.ProcessedAt = txTime

		tx, err := Rehydrate(params)
		if err != nil {
			t.Fatalf("Rehydrate unexpected error: %v", err)
		}
		if tx.State() != StateRejected {
			t.Errorf("State() = %q, want %q", tx.State(), StateRejected)
		}
		if tx.FailureCode() != FailureBetInsufficientFunds {
			t.Errorf("FailureCode() = %q, want %q", tx.FailureCode(), FailureBetInsufficientFunds)
		}
	})

	t.Run("rejeicoes_estruturais", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(p *RehydrateParams)
			want   error
		}{
			{name: "id_vazio", mutate: func(p *RehydrateParams) { p.ID = "" }, want: ErrInvalidID},
			{name: "kind_invalido", mutate: func(p *RehydrateParams) { p.Kind = "NOPE" }, want: ErrInvalidKind},
			{name: "state_invalido", mutate: func(p *RehydrateParams) { p.State = "WEIRD" }, want: ErrInvalidState},
			{name: "valor_zero_em_bet", mutate: func(p *RehydrateParams) { p.Amount = mustMoney(t, "0.00", money.BRL) }, want: ErrInvalidAmount},
			{name: "timestamps_ausentes", mutate: func(p *RehydrateParams) { p.CreatedAt = time.Time{} }, want: ErrInvalidTimestamp},
			{name: "attempts_negativas", mutate: func(p *RehydrateParams) { p.Attempts = -1 }, want: ErrNegativeAttempts},
			{name: "failure_code_invalido", mutate: func(p *RehydrateParams) { p.FailureCode = "NOPE" }, want: ErrInvalidFailureCode},
			{name: "interno_que_nao_e_opening", mutate: func(p *RehydrateParams) {
				p.Origin = OriginInternal
			}, want: ErrInconsistentOrigin},
		}

		// Cada caso espera um sentinela específico (errors.Is), não o texto do erro.
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				params := base
				tc.mutate(&params)

				_, err := Rehydrate(params)
				if err == nil {
					t.Fatalf("Rehydrate expected error, got nil")
				}
				if !errors.Is(err, tc.want) {
					t.Errorf("error = %v, want sentinel %v", err, tc.want)
				}
			})
		}
	})

	t.Run("externo_sem_metadados", func(t *testing.T) {
		params := base
		params.ProviderID = ""

		if _, err := Rehydrate(params); !errors.Is(err, ErrMissingExternalMetadata) {
			t.Errorf("error = %v, want ErrMissingExternalMetadata", err)
		}
	})
}

// TestComputePayloadHash cobre o hash determinístico dos campos de negócio (§9).
