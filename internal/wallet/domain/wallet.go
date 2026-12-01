package wallet

import (
	"errors"
	"fmt"
)

var (
	ErrUninitialized = errors.New("wallet: uninitialized value")
	ErrInvalidID     = errors.New("wallet: invalid id")
	ErrInvalidPlayer = errors.New("wallet: invalid player id")

	// ErrNegativeInitialBalance: a abertura não aceita saldo inicial negativo.
	ErrNegativeInitialBalance = errors.New("wallet: negative initial balance")

	// ErrNonPositiveAmount: valor <= 0. BET/WIN/REFUND/ROLLBACK exigem > 0 (§7);
	// LOSS tem valor 0 e por isso não chama Debit/Credit.
	ErrNonPositiveAmount = errors.New("wallet: amount must be strictly positive")

	// ErrInsufficientFunds: débito maior que o saldo disponível (§7).
	ErrInsufficientFunds = errors.New("wallet: insufficient funds")

	ErrInvalidVersion   = errors.New("wallet: invalid version")
	ErrInvalidBalance   = errors.New("wallet: negative balance")
	ErrInvalidTimestamp = errors.New("wallet: invalid timestamp")
)

// ID é a identidade da carteira (formato opaco; o UUIDv7 é gerado pelo adapter).
type ID string

// PlayerID identifica o jogador dono da carteira.
type PlayerID string

// NewID valida estruturalmente a identidade (não vazia, sem espaços), não o formato.
func NewID(raw string) (ID, error) {
	if isBlank(raw) {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidID)
	}
	return ID(raw), nil
}

func NewPlayerID(raw string) (PlayerID, error) {
	if isBlank(raw) {
		return "", fmt.Errorf("%w: must not be empty", ErrInvalidPlayer)
	}
	return PlayerID(raw), nil
}

func (id ID) String() string { return string(id) }

func (p PlayerID) String() string { return string(p) }

// isBlank evita a alocação de strings.TrimSpace (regra única e reutilizável).
func isBlank(s string) bool {
	if s == "" {
		return true
	}
	for i := 0; i < len(s); i++ {
		if s[i] != ' ' && s[i] != '\t' && s[i] != '\r' && s[i] != '\n' {
			return false
		}
	}
	return true
}

// Direction indica o sentido de uma movimentação. O texto casa exatamente com o
// CHECK da coluna `direction` em `wallet_ledger_entries` (sem tradução no adapter).
