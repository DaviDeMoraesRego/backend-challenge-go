package transaction

import (
	"errors"
	"testing"
)

func TestParseKind(t *testing.T) {
	valid := []string{"OPENING", "BET", "WIN", "LOSS", "REFUND", "ROLLBACK"}
	for _, raw := range valid {
		t.Run("valido_"+raw, func(t *testing.T) {
			kind, err := ParseKind(raw)
			if err != nil {
				t.Fatalf("ParseKind(%q) unexpected error: %v", raw, err)
			}
			if kind.String() != raw {
				t.Errorf("String() = %q, want %q", kind.String(), raw)
			}
		})
	}

	invalid := []string{"", "bet", "Bet", "DESCONHECIDO", "BET ", " BET", "BETT"}
	for _, raw := range invalid {
		t.Run("invalido_"+raw, func(t *testing.T) {
			// Não normalizamos caixa: "bet" é rejeitado em vez de virar "BET",
			// porque normalizar silenciosamente mudaria o hash de idempotência.
			if _, err := ParseKind(raw); !errors.Is(err, ErrInvalidKind) {
				t.Errorf("ParseKind(%q) error = %v, want ErrInvalidKind", raw, err)
			}
		})
	}
}

// TestKindRules cobre a política de VALOR ZERO e a classificação por tipo (§7).
func TestKindRules(t *testing.T) {
	cases := []struct {
		kind        Kind
		allowsZero  bool
		isExternal  bool
		isReversal  bool
		movesWallet bool
	}{
		// OPENING: interno, aceita zero (mas zero NÃO gera OPENING no fluxo), move carteira.
		{kind: KindOpening, allowsZero: true, isExternal: false, isReversal: false, movesWallet: true},
		// BET: externo, exige > 0, move a carteira (débito).
		{kind: KindBet, allowsZero: false, isExternal: true, isReversal: false, movesWallet: true},
		// WIN: externo, exige > 0, move a carteira (crédito).
		{kind: KindWin, allowsZero: false, isExternal: true, isReversal: false, movesWallet: true},
		// LOSS: único externo que NÃO move a carteira e EXIGE valor zero (§7).
		{kind: KindLoss, allowsZero: true, isExternal: true, isReversal: false, movesWallet: false},
		// REFUND: reversão, exige > 0.
		{kind: KindRefund, allowsZero: false, isExternal: true, isReversal: true, movesWallet: true},
		// ROLLBACK: reversão, exige > 0.
		{kind: KindRollback, allowsZero: false, isExternal: true, isReversal: true, movesWallet: true},
	}

	for _, tc := range cases {
		t.Run(string(tc.kind), func(t *testing.T) {
			if got := tc.kind.AllowsZeroAmount(); got != tc.allowsZero {
				t.Errorf("AllowsZeroAmount() = %v, want %v", got, tc.allowsZero)
			}
			if got := tc.kind.RequiresPositiveAmount(); got == tc.allowsZero {
				t.Errorf("RequiresPositiveAmount() inconsistente com AllowsZeroAmount()")
			}
			if got := tc.kind.IsExternal(); got != tc.isExternal {
				t.Errorf("IsExternal() = %v, want %v", got, tc.isExternal)
			}
			if got := tc.kind.IsReversal(); got != tc.isReversal {
				t.Errorf("IsReversal() = %v, want %v", got, tc.isReversal)
			}
			if got := tc.kind.MovesWallet(); got != tc.movesWallet {
				t.Errorf("MovesWallet() = %v, want %v", got, tc.movesWallet)
			}
		})
	}
}

// TestAllowsReferenceFrom: REFUND só reverte BET; ROLLBACK reverte BET, WIN ou REFUND (§7).
func TestAllowsReferenceFrom(t *testing.T) {
	cases := []struct {
		referenced Kind
		reversal   Kind
		want       bool
	}{
		{referenced: KindBet, reversal: KindRefund, want: true},
		{referenced: KindWin, reversal: KindRefund, want: false},
		{referenced: KindLoss, reversal: KindRefund, want: false},
		{referenced: KindRefund, reversal: KindRefund, want: false},
		{referenced: KindBet, reversal: KindRollback, want: true},
		{referenced: KindWin, reversal: KindRollback, want: true},
		{referenced: KindRefund, reversal: KindRollback, want: true},
		{referenced: KindLoss, reversal: KindRollback, want: false},
		{referenced: KindBet, reversal: KindBet, want: false},
	}

	for _, tc := range cases {
		t.Run(string(tc.reversal)+"_de_"+string(tc.referenced), func(t *testing.T) {
			if got := tc.referenced.AllowsReferenceFrom(tc.reversal); got != tc.want {
				t.Errorf("AllowsReferenceFrom() = %v, want %v", got, tc.want)
			}
		})
	}
}

// TestStateMachine_Complete valida a máquina de estados par a par, cobrindo inclusive
// transições que a API pública não expõe.
