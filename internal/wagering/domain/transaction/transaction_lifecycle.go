package transaction

import (
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func (t *Transaction) MarkProcessed(resultBalance money.Money, now time.Time) error {
	if t == nil || t.id == "" {
		return ErrUninitialized
	}
	if err := t.state.validateTransition(StateProcessed); err != nil {
		return err
	}
	if resultBalance.Currency().IsZero() {
		return fmt.Errorf("%w: result balance has no currency", money.ErrUninitialized)
	}
	if now.IsZero() {
		return fmt.Errorf("%w: transition time", ErrInvalidTimestamp)
	}

	ts := now.UTC()
	t.state = StateProcessed
	t.resultBalance = SomeMoney(resultBalance)
	t.failureCode = "" // sucesso limpa qualquer código de falha anterior
	t.processedAt = ts
	t.updatedAt = ts
	t.nextRetryAt = time.Time{} // não há mais o que reagendar
	return nil
}

// MarkRejected leva a transação a REJECTED (terminal) com código de falha estável
// (§7). É o caminho de rejeição de negócio, não de erro de I/O.
func (t *Transaction) MarkRejected(code FailureCode, now time.Time) error {
	return t.markTerminalFailure(StateRejected, code, now)
}

// MarkFailed leva a transação a FAILED (terminal): falha permanente de
// infraestrutura (§6.3). Diferente de REJECTED, não é regra de negócio.
func (t *Transaction) MarkFailed(code FailureCode, now time.Time) error {
	return t.markTerminalFailure(StateFailed, code, now)
}

// markTerminalFailure concentra a lógica compartilhada por REJECTED e FAILED.
func (t *Transaction) markTerminalFailure(target State, code FailureCode, now time.Time) error {
	if t == nil || t.id == "" {
		return ErrUninitialized
	}
	if !code.IsValid() {
		return fmt.Errorf("%w: %q", ErrInvalidFailureCode, code)
	}
	if now.IsZero() {
		return fmt.Errorf("%w: transition time", ErrInvalidTimestamp)
	}
	if err := t.state.validateTransition(target); err != nil {
		return err
	}

	ts := now.UTC()
	t.state = target
	t.failureCode = code
	t.updatedAt = ts
	t.processedAt = ts
	t.nextRetryAt = time.Time{}
	return nil
}

// MarkPendingReference leva PENDING -> PENDING_REFERENCE (§6.3/§7), agendando a
// próxima tentativa e incrementando `attempts`. Serve tanto para a primeira espera
// quanto para cada reagendamento, permitindo backoff exponencial até o teto.
func (t *Transaction) MarkPendingReference(code FailureCode, nextRetryAt time.Time, now time.Time) error {
	if t == nil || t.id == "" {
		return ErrUninitialized
	}
	if !code.IsValid() {
		return fmt.Errorf("%w: %q", ErrInvalidFailureCode, code)
	}
	if now.IsZero() || nextRetryAt.IsZero() {
		return fmt.Errorf("%w: pending reference schedule", ErrInvalidTimestamp)
	}
	if err := t.state.validateTransition(StatePendingReference); err != nil {
		return err
	}

	ts := now.UTC()
	t.state = StatePendingReference
	t.failureCode = code
	t.attempts++
	t.nextRetryAt = nextRetryAt.UTC()
	t.updatedAt = ts
	return nil
}

// AttachResolvedReference registra a referência interna resolvida (§6.3). Não muda
// estado: é informação de auditoria e base para a regra de reversão única.
func (t *Transaction) AttachResolvedReference(referenceID ID, now time.Time) error {
	if t == nil || t.id == "" {
		return ErrUninitialized
	}
	if err := validateID(referenceID); err != nil {
		return err
	}
	if now.IsZero() {
		return fmt.Errorf("%w: reference resolution time", ErrInvalidTimestamp)
	}
	t.referenceTransactionID = SomeID(referenceID)
	t.updatedAt = now.UTC()
	return nil
}

// Acessores (somente leitura): único jeito de observar o agregado de fora do pacote.
