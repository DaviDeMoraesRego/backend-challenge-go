package wallet

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

type Wallet struct {
	id        ID
	playerID  PlayerID
	currency  money.Currency
	balance   money.Money
	version   int64
	createdAt time.Time
	updatedAt time.Time
}

// New cria uma carteira nova com saldo inicial. A moeda da carteira É a do saldo
// inicial (não há parâmetro separado, então não podem divergir). Saldo inicial zero
// cria a carteira sem OPENING, ledger ou eventos (§9) — decisão da camada de aplicação.
func New(id ID, playerID PlayerID, initialBalance money.Money, now time.Time) (*Wallet, error) {
	if isBlank(string(id)) {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidID)
	}
	if isBlank(string(playerID)) {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidPlayer)
	}
	if now.IsZero() {
		return nil, fmt.Errorf("%w: creation time is required", ErrInvalidTimestamp)
	}
	// O saldo inicial vem de fora e pode estar não inicializado (moeda vazia).
	if initialBalance.Currency().IsZero() {
		return nil, fmt.Errorf("%w: initial balance has no currency", money.ErrUninitialized)
	}
	if initialBalance.IsNegative() {
		return nil, fmt.Errorf("%w: %s", ErrNegativeInitialBalance, initialBalance)
	}

	ts := now.UTC()
	return &Wallet{
		id:        id,
		playerID:  playerID,
		currency:  initialBalance.Currency(),
		balance:   initialBalance,
		version:   1, // §6.2: versão inicial é 1, inclusive após o crédito de abertura
		createdAt: ts,
		updatedAt: ts,
	}, nil
}

// Rehydrate reconstrói a carteira a partir de dados persistidos. NÃO reaplica
// movimentações, transições nem eventos (§6): apenas valida o estado lido. Reidratar
// via Credit(balance) geraria lançamentos e eventos fictícios a cada leitura.
func Rehydrate(
	id ID,
	playerID PlayerID,
	balance money.Money,
	version int64,
	createdAt time.Time,
	updatedAt time.Time,
) (*Wallet, error) {
	if isBlank(string(id)) {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidID)
	}
	if isBlank(string(playerID)) {
		return nil, fmt.Errorf("%w: must not be empty", ErrInvalidPlayer)
	}
	if balance.Currency().IsZero() {
		return nil, fmt.Errorf("%w: hydrated balance has no currency", money.ErrUninitialized)
	}
	// Saldo negativo persistido é dado corrompido.
	if balance.IsNegative() {
		return nil, fmt.Errorf("%w: %s", ErrInvalidBalance, balance)
	}
	if version < 1 {
		return nil, fmt.Errorf("%w: version must be >= 1, got %d", ErrInvalidVersion, version)
	}
	if createdAt.IsZero() || updatedAt.IsZero() {
		return nil, fmt.Errorf("%w: timestamps are required", ErrInvalidTimestamp)
	}

	return &Wallet{
		id:        id,
		playerID:  playerID,
		currency:  balance.Currency(),
		balance:   balance,
		version:   version,
		createdAt: createdAt.UTC(),
		updatedAt: updatedAt.UTC(),
	}, nil
}

func (w *Wallet) ID() ID { return w.id }

func (w *Wallet) PlayerID() PlayerID { return w.playerID }

func (w *Wallet) Currency() money.Currency { return w.currency }

// Balance devolve Money por valor — imutável, não há como alterar o saldo interno.
func (w *Wallet) Balance() money.Money { return w.balance }

// Version: 1 na criação; incrementa apenas quando o saldo muda (§6.2).
func (w *Wallet) Version() int64 { return w.version }

func (w *Wallet) CreatedAt() time.Time { return w.createdAt }

func (w *Wallet) UpdatedAt() time.Time { return w.updatedAt }

func (w *Wallet) HasBalance() bool { return w.balance.IsPositive() }

// Debit reduz o saldo respeitando as invariantes do §6.2 e devolve a descrição
// exata da movimentação (ledger e eventos). Receiver de ponteiro: muta o estado.
