package wallet

import (
	"fmt"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

type Direction string

const (
	Debit  Direction = "DEBIT"
	Credit Direction = "CREDIT"
)

func (d Direction) String() string { return string(d) }

// Movement descreve exatamente o que uma movimentação fez. Alimenta o lançamento
// do ledger (§6.4) e o evento WalletBalanceChanged (§11) sem recálculo externo.
type Movement struct {
	direction     Direction
	amount        money.Money
	balanceBefore money.Money
	balanceAfter  money.Money
	version       int64
}

func (m Movement) Direction() Direction { return m.direction }

func (m Movement) Amount() money.Money { return m.amount }

func (m Movement) BalanceBefore() money.Money { return m.balanceBefore }

func (m Movement) BalanceAfter() money.Money { return m.balanceAfter }

func (m Movement) WalletVersion() int64 { return m.version }

// NewOpeningMovement descreve a movimentação de abertura: saldo anterior zero,
// posterior igual ao saldo inicial e versão 1 (a abertura faz parte da criação,
// não é uma mudança subsequente de saldo — §6.2/§9). O chamador deve checar
// `initialBalance.IsPositive()` antes: saldo inicial zero não gera OPENING.
func NewOpeningMovement(initialBalance money.Money) (Movement, error) {
	if initialBalance.Currency().IsZero() {
		return Movement{}, fmt.Errorf("%w: opening balance has no currency", money.ErrUninitialized)
	}
	if !initialBalance.IsPositive() {
		// Zero ou negativo na abertura não é movimentação válida (§7/§9).
		return Movement{}, fmt.Errorf("%w: opening balance %s", ErrNonPositiveAmount, initialBalance)
	}
	zero, err := money.Zero(initialBalance.Currency())
	if err != nil {
		return Movement{}, err
	}
	return Movement{
		direction:     Credit,
		amount:        initialBalance,
		balanceBefore: zero,
		balanceAfter:  initialBalance,
		version:       1,
	}, nil
}

// Wallet é a raiz do agregado financeiro (§6.2). Campos não-exportados: toda
// regra de saldo passa por Debit/Credit e o adapter Postgres reidrata via métodos.
