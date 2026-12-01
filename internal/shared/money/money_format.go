package money

import (
	"bytes"
	"encoding/json"
	"fmt"
)

func (m Money) String() string {
	// Absoluto em uint64 para não estourar em math.MinInt64.
	abs := absUint64(m.amountMinor)
	whole := abs / 100
	frac := abs % 100
	sign := ""
	if m.amountMinor < 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, whole, frac)
}

// moneyJSON é o envelope do contrato externo (§9):
//
//	{"amount":"25.00","currency":"BRL"}
//
// `amount` é string de propósito: número JSON viraria float64 no consumidor (§5.1).
type moneyJSON struct {
	Amount   string   `json:"amount"`
	Currency Currency `json:"currency"`
}

// MarshalJSON serializa no contrato externo. Money não inicializado falharia com
// {"currency":""} — melhor falhar alto.
func (m Money) MarshalJSON() ([]byte, error) {
	if err := m.validate(); err != nil {
		return nil, err
	}
	return json.Marshal(moneyJSON{Amount: m.String(), Currency: m.currency})
}

// UnmarshalJSON faz parsing estrito: DisallowUnknownFields recusa campos extras e
// `amount` deve ser string, então número JSON no payload falha aqui (§5.1).
func (m *Money) UnmarshalJSON(data []byte) error {
	var raw struct {
		Amount   string   `json:"amount"`
		Currency Currency `json:"currency"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&raw); err != nil {
		return fmt.Errorf("%w: cannot decode money object: %v", ErrInvalidAmount, err)
	}
	currency, err := NewCurrency(string(raw.Currency))
	if err != nil {
		return err
	}
	parsed, err := Parse(raw.Amount, currency)
	if err != nil {
		return err
	}
	*m = parsed
	return nil
}

// addChecked soma a+b devolvendo ok=false se houver overflow de int64.
// Se `b` é positivo, estoura quando a > MaxInt64 - b (reescrito para evitar a soma).
