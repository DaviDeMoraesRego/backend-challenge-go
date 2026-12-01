package wallet

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func (w *Wallet) Debit(amount money.Money, now time.Time) (Movement, error) {
	var zero Movement

	if err := w.validateForMovement(amount, now); err != nil {
		return zero, err
	}

	// Compare já valida moeda compatível.
	comparison, err := w.balance.Compare(amount)
	if err != nil {
		return zero, err
	}
	if comparison < 0 {
		// §6.2/§7: débito não pode levar o saldo abaixo de zero.
		return zero, fmt.Errorf("%w: balance %s, debit %s", ErrInsufficientFunds, w.balance, amount)
	}

	// Sub já validou moeda; o erro restante só pode ser overflow.
	newBalance, err := w.balance.Sub(amount)
	if err != nil {
		return zero, err
	}

	// Saldo anterior guardado antes de sobrescrever (ledger e evento exigem).
	before := w.balance
	ts := now.UTC()

	w.balance = newBalance
	w.version++ // §6.2: incrementa somente porque houve mudança de saldo
	w.updatedAt = ts

	return Movement{
		direction:     Debit,
		amount:        amount,
		balanceBefore: before,
		balanceAfter:  newBalance,
		version:       w.version,
	}, nil
}

// Credit aumenta o saldo. Mesma estrutura de Debit, mas sem validação de saldo
// suficiente.
func (w *Wallet) Credit(amount money.Money, now time.Time) (Movement, error) {
	var zero Movement

	if err := w.validateForMovement(amount, now); err != nil {
		return zero, err
	}

	// Add valida moeda compatível e detecta overflow.
	newBalance, err := w.balance.Add(amount)
	if err != nil {
		return zero, err
	}

	before := w.balance
	ts := now.UTC()

	w.balance = newBalance
	w.version++
	w.updatedAt = ts

	return Movement{
		direction:     Credit,
		amount:        amount,
		balanceBefore: before,
		balanceAfter:  newBalance,
		version:       w.version,
	}, nil
}

// validateForMovement centraliza as pré-condições comuns a débito e crédito.
// As regras específicas (saldo suficiente no débito) ficam no método respectivo.
func (w *Wallet) validateForMovement(amount money.Money, now time.Time) error {
	if w == nil {
		// Receiver de ponteiro pode ser chamado em nil; sem isso, w.currency daria panic.
		return ErrUninitialized
	}
	if w.id == "" {
		return ErrUninitialized
	}
	if amount.Currency().IsZero() {
		return fmt.Errorf("%w: movement has no currency", money.ErrUninitialized)
	}
	if !amount.IsPositive() {
		// §7: BET/WIN/REFUND/ROLLBACK exigem valor > 0 (LOSS não movimenta).
		return fmt.Errorf("%w: got %s", ErrNonPositiveAmount, amount)
	}
	if !amount.Currency().Equal(w.currency) {
		// §6.2: moeda da movimentação deve coincidir com a da carteira.
		return fmt.Errorf("%w: wallet is %s, movement is %s", money.ErrCurrencyMismatch, w.currency, amount.Currency())
	}
	if now.IsZero() {
		return fmt.Errorf("%w: movement time is required", ErrInvalidTimestamp)
	}
	return nil
}
