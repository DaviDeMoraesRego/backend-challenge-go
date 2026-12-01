package money

import (
	"errors"
	"fmt"
	"math"
	"strings"
)

var (
	// ErrInvalidAmount: string não é decimal válido dentro das regras.
	ErrInvalidAmount = errors.New("money: invalid amount")

	// ErrCurrencyMismatch: §6.1 — aritmética e comparação exigem moedas iguais.
	ErrCurrencyMismatch = errors.New("money: currency mismatch")

	// ErrOverflow: resultado não cabe em int64 (parsing, soma, subtração, negação).
	ErrOverflow = errors.New("money: overflow")

	// ErrUninitialized: valor não passou pelo construtor (§6).
	ErrUninitialized = errors.New("money: uninitialized value")
)

// Money é o Value Object imutável: unidades mínimas (centavos) + moeda.
// int64 cobre -2^63 a 2^63-1 centavos; fora disso, ErrOverflow. Nunca float (§5.1).
type Money struct {
	amountMinor int64
	currency    Currency
}

// New constrói um Money a partir de unidades mínimas (centavos).
// Aceita negativos (válidos em diferenças internas, §6.1); Parse é a fronteira externa.
func New(amountMinor int64, currency Currency) (Money, error) {
	// Construtores nunca confiam no tipo: `Currency("brl")` burlaria a validação.
	if _, err := NewCurrency(currency.String()); err != nil {
		return Money{}, err
	}
	return Money{amountMinor: amountMinor, currency: currency}, nil
}

// Zero devolve o neutro aditivo de uma moeda (`Money{}` não tem moeda).
func Zero(currency Currency) (Money, error) {
	return New(0, currency)
}

// Parse converte uma string decimal da fronteira externa para Money.
//
// Regras de aceitação (definem o hash de idempotência §9): parte inteira obrigatória,
// no máximo um ponto, até 2 casas decimais, sem sinal, sem notação científica e sem
// espaços. "25" e "25.5" normalizam para 2500 e 2550 centavos — a normalização é
// determinística e ocorre ANTES do hash, então valores equivalentes produzem o mesmo.
func Parse(amount string, currency Currency) (Money, error) {
	cur, err := NewCurrency(currency.String())
	if err != nil {
		return Money{}, err
	}
	minor, err := parseMinorUnits(amount)
	if err != nil {
		return Money{}, err
	}
	return Money{amountMinor: minor, currency: cur}, nil
}

// parseMinorUnits é a rotina interna de parsing (valida o valor; a moeda é validada por Parse).
func parseMinorUnits(amount string) (int64, error) {
	if amount == "" {
		return 0, fmt.Errorf("%w: empty string", ErrInvalidAmount)
	}
	if strings.ContainsAny(amount, " \t\r\n") {
		return 0, fmt.Errorf("%w: %q must not contain whitespace", ErrInvalidAmount, amount)
	}
	if strings.Count(amount, ".") > 1 {
		return 0, fmt.Errorf("%w: %q has more than one decimal separator", ErrInvalidAmount, amount)
	}
	integerPart := amount
	fractionPart := ""
	hasDot := strings.IndexByte(amount, '.') >= 0
	if hasDot {
		dot := strings.IndexByte(amount, '.')
		integerPart = amount[:dot]
		fractionPart = amount[dot+1:]
	}
	if integerPart == "" {
		return 0, fmt.Errorf("%w: %q is missing the integer part", ErrInvalidAmount, amount)
	}
	if hasDot && fractionPart == "" {
		return 0, fmt.Errorf("%w: %q is missing the fractional part", ErrInvalidAmount, amount)
	}
	// Escala máxima de 2 casas (§6.1): impede perda silenciosa.
	if len(fractionPart) > 2 {
		return 0, fmt.Errorf("%w: %q has more than 2 decimal places", ErrInvalidAmount, amount)
	}
	// Este laço rejeita '-', '+', 'e'/'E', 'N'/'I' e qualquer não-dígito.
	for i := 0; i < len(integerPart); i++ {
		if integerPart[i] < '0' || integerPart[i] > '9' {
			return 0, fmt.Errorf("%w: %q contains invalid character %q", ErrInvalidAmount, amount, integerPart[i])
		}
	}
	for i := 0; i < len(fractionPart); i++ {
		if fractionPart[i] < '0' || fractionPart[i] > '9' {
			return 0, fmt.Errorf("%w: %q contains invalid character %q", ErrInvalidAmount, amount, fractionPart[i])
		}
	}

	// Acumula a parte inteira com checagem de overflow a cada dígito.
	var whole int64
	for i := 0; i < len(integerPart); i++ {
		digit := int64(integerPart[i] - '0')
		// whole*10+digit > MaxInt64 reescrito como divisão para evitar o overflow.
		if whole > (math.MaxInt64-digit)/10 {
			return 0, fmt.Errorf("%w: %q exceeds maximum representable amount", ErrOverflow, amount)
		}
		whole = whole*10 + digit
	}
	wholeInCents, ok := mulChecked(whole, 100)
	if !ok {
		return 0, fmt.Errorf("%w: %q exceeds maximum representable amount", ErrOverflow, amount)
	}
	// "5" fracionário significa 50 centavos: padroniza à direita até 2 dígitos.
	for len(fractionPart) < 2 {
		fractionPart += "0"
	}
	var cents int64
	for i := 0; i < len(fractionPart); i++ {
		cents = cents*10 + int64(fractionPart[i]-'0')
	}
	total, ok := addChecked(wholeInCents, cents)
	if !ok {
		return 0, fmt.Errorf("%w: %q exceeds maximum representable amount", ErrOverflow, amount)
	}
	return total, nil
}

// AmountMinor é o valor persistido em BIGINT e usado nos cálculos internos (§5.1).
func (m Money) AmountMinor() int64 { return m.amountMinor }

func (m Money) Currency() Currency { return m.currency }

// validate rejeita o zero value `Money{}` (valor de domínio não inicializado, §6).
func (m Money) validate() error {
	if m.currency.IsZero() {
		return ErrUninitialized
	}
	return nil
}

// Add soma dois valores da mesma moeda. Dinheiro não representável é condição de
// negócio, não bug: retorna erro em vez de panic (o spec proíbe panic em rejeição).
