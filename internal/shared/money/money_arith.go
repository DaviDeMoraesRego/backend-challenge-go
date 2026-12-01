package money

import (
	"fmt"
)

func (m Money) Add(other Money) (Money, error) {
	if err := m.validate(); err != nil {
		return Money{}, err
	}
	if err := other.validate(); err != nil {
		return Money{}, err
	}
	if !m.currency.Equal(other.currency) {
		return Money{}, fmt.Errorf("%w: cannot add %s to %s", ErrCurrencyMismatch, other.currency, m.currency)
	}
	sum, ok := addChecked(m.amountMinor, other.amountMinor)
	if !ok {
		return Money{}, fmt.Errorf("%w: adding %s to %s", ErrOverflow, other, m)
	}
	return Money{amountMinor: sum, currency: m.currency}, nil
}

// Sub subtrai `other` de `m`. O resultado pode ser negativo (diferenças internas
// são válidas); barrar saldo negativo é papel do agregado Wallet e do banco.
func (m Money) Sub(other Money) (Money, error) {
	if err := m.validate(); err != nil {
		return Money{}, err
	}
	if err := other.validate(); err != nil {
		return Money{}, err
	}
	if !m.currency.Equal(other.currency) {
		return Money{}, fmt.Errorf("%w: cannot subtract %s from %s", ErrCurrencyMismatch, other.currency, m.currency)
	}
	diff, ok := subChecked(m.amountMinor, other.amountMinor)
	if !ok {
		return Money{}, fmt.Errorf("%w: subtracting %s from %s", ErrOverflow, other, m)
	}
	return Money{amountMinor: diff, currency: m.currency}, nil
}

// Negate inverte o sinal. MinInt64 é o caso não representável: -(2^63) estouraria
// silenciosamente (wrap), então retorna ErrOverflow.
func (m Money) Negate() (Money, error) {
	if err := m.validate(); err != nil {
		return Money{}, err
	}
	neg, ok := negChecked(m.amountMinor)
	if !ok {
		return Money{}, fmt.Errorf("%w: negating %s", ErrOverflow, m)
	}
	return Money{amountMinor: neg, currency: m.currency}, nil
}

// Compare devolve -1, 0 ou 1. Comparar moedas diferentes é erro de contrato, não
// ordenação arbitrária — daí o (int, error).
func (m Money) Compare(other Money) (int, error) {
	if err := m.validate(); err != nil {
		return 0, err
	}
	if err := other.validate(); err != nil {
		return 0, err
	}
	if !m.currency.Equal(other.currency) {
		return 0, fmt.Errorf("%w: cannot compare %s with %s", ErrCurrencyMismatch, m.currency, other.currency)
	}
	switch {
	case m.amountMinor < other.amountMinor:
		return -1, nil
	case m.amountMinor > other.amountMinor:
		return 1, nil
	default:
		return 0, nil
	}
}

// Equal compara moeda e quantidade. Moedas diferentes não são iguais (não é erro).
func (m Money) Equal(other Money) bool {
	return m.currency == other.currency && m.amountMinor == other.amountMinor
}

func (m Money) IsZero() bool { return m.amountMinor == 0 }

// IsPositive: BET/WIN/REFUND/ROLLBACK exigem valor > 0 (§7).
func (m Money) IsPositive() bool { return m.amountMinor > 0 }

func (m Money) IsNegative() bool { return m.amountMinor < 0 }

// String devolve a forma canônica decimal com exatamente 2 casas.
// Exemplos: 2500 -> "25.00"; -5 -> "-0.05"; 0 -> "0.00".
