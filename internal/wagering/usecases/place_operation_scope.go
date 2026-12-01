package usecases

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/domain/transaction"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	wallet "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/domain"
)

func (s *PlaceWagerOperationService) executeInScope(
	ctx context.Context,
	scope ports.TxScope,
	cmd ports.PlaceOperationCommand,
	parsed parsedOperation,
	correlationID string,
	now time.Time,
	result *ports.PlaceOperationResult,
) error {
	// 4.1) Inbox (§6.5) — somente no caminho SQS.
	if cmd.InboxConsumer != "" {
		if err := s.ensureInbox(ctx, scope, cmd); err != nil {
			return err
		}
	}

	// 4.2) Idempotência (§9): primeira consulta pela chave de idempotência.
	existing, err := scope.Transactions().FindByIDempotencyKey(ctx, parsed.idempotencyKey)
	switch {
	case err == nil:
		// A chave já existe. Duas possibilidades:
		if existing.PayloadHash() != parsed.payloadHash {
			// Conteúdo DIFERENTE com a mesma chave -> 409 (§9).
			return fmt.Errorf("%w: idempotency key %q reused with different payload",
				ports.ErrConflict, parsed.idempotencyKey)
		}
		// Conteúdo IGUAL -> REPLAY: devolvemos o resultado PERSISTIDO, sem
		// reaplicar nada (§9), inclusive `idempotentReplay: true`.
		*result = replayOf(existing)
		return nil

	case !errors.Is(err, ports.ErrNotFound):
		// Falha de leitura (banco fora, por exemplo): transitória. NÃO é replay.
		return err
	}

	// Chave nova: verificamos o PAR EXTERNO. §9: uma operação identificada por
	// (providerId, externalTransactionId) não pode ser reaplicada com outra chave.
	duplicated, err := scope.Transactions().FindByProviderAndExternalID(ctx, parsed.providerID, parsed.externalID)
	switch {
	case err == nil:
		// Encontrar o par externo NÃO é conflito automático: a requisição vencedora
		// pode ter comitado entre as duas consultas, tornando isto um replay. A
		// distinção correta é comparar a CHAVE da transação encontrada (§9: par
		// externo com outra chave é conflito; com a mesma chave é reenvio legítimo).
		if duplicated.IdempotencyKey() != parsed.idempotencyKey {
			return fmt.Errorf("%w: operation %s/%s already exists under idempotency key %q",
				ports.ErrConflict, parsed.providerID, parsed.externalID, duplicated.IdempotencyKey())
		}

		// Mesma chave: resta conferir o CONTEÚDO. Mesma chave e conteúdo diferente
		// continua sendo 409.
		if duplicated.PayloadHash() != parsed.payloadHash {
			return fmt.Errorf("%w: idempotency key %q reused with different payload",
				ports.ErrConflict, parsed.idempotencyKey)
		}

		*result = replayOf(duplicated)
		return nil

	case !errors.Is(err, ports.ErrNotFound):
		return err
	}

	// 4.3) Aplicação das regras (§7). A carteira é travada com SELECT ... FOR UPDATE
	// antes de qualquer decisão: leitura, decisão e escrita ficam serializadas por
	// carteira entre processos (§8), sem lock global (§5.6).
	w, err := scope.Wallets().LockByID(ctx, parsed.walletID)
	if err != nil {
		if errors.Is(err, ports.ErrNotFound) {
			// Carteira inexistente é 404, não rejeição persistida: wallet_id é NOT NULL
			// com FK, então não há transação a gravar. WALLET_NOT_FOUND fica para o caso
			// de posse (carteira de outro jogador), em que o FK é satisfeito.
			return fmt.Errorf("%w: wallet %s", ports.ErrNotFound, parsed.walletID)
		}
		return err
	}

	// Re-checagem da idempotência já com o lock da carteira. Sem isto, sob concorrência
	// as requisições que passaram juntas pela verificação inicial (sem lock) poderiam
	// perder a corrida do índice único antes do vencedor comitar (invisível no READ
	// COMMITTED), gerando 500. Com o lock, quando a segunda obtém a linha o vencedor JÁ
	// comitou e a leitura devolve replay. A verificação inicial permanece para evitar
	// pegar o lock quando o replay já pode ser respondido sem tocar na carteira.
	if existing, err := scope.Transactions().FindByIDempotencyKey(ctx, parsed.idempotencyKey); err == nil {
		if existing.PayloadHash() != parsed.payloadHash {
			return fmt.Errorf("%w: idempotency key %q reused with different payload",
				ports.ErrConflict, parsed.idempotencyKey)
		}
		*result = replayOf(existing)
		return nil
	} else if !errors.Is(err, ports.ErrNotFound) {
		return err
	}

	// Coerência carteira x operação: o jogador precisa ser o dono da carteira. Usamos
	// o MESMO código de carteira inexistente para não revelar a existência de carteira
	// de outro jogador (mesma lógica de isolamento entre provedores, §2).
	if w.PlayerID() != parsed.playerID {
		return s.reject(ctx, scope, cmd, parsed, correlationID, now, transaction.FailureWalletNotFound, result)
	}
	if !w.Currency().Equal(parsed.amount.Currency()) {
		return s.reject(ctx, scope, cmd, parsed, correlationID, now, transaction.FailureCurrencyMismatch, result)
	}

	switch parsed.kind {
	case transaction.KindLoss:
		// §7: LOSS não movimenta a carteira (sem ledger, saldo ou versão), mas conclui
		// com sucesso e produz WagerTransactionProcessed (§11).
		return s.completeWithoutMovement(ctx, scope, cmd, parsed, correlationID, now, w, result)

	case transaction.KindBet:
		movement, err := w.Debit(parsed.amount, now)
		if err != nil {
			if errors.Is(err, wallet.ErrInsufficientFunds) {
				return s.reject(ctx, scope, cmd, parsed, correlationID, now, transaction.FailureBetInsufficientFunds, result)
			}
			return err
		}
		// Não há referência em BET: passamos um OptionalID vazio.
		return s.completeWithMovement(ctx, scope, cmd, parsed, correlationID, now, w, movement, transaction.NoID(), result)

	case transaction.KindWin:
		movement, err := w.Credit(parsed.amount, now)
		if err != nil {
			return err
		}
		return s.completeWithMovement(ctx, scope, cmd, parsed, correlationID, now, w, movement, transaction.NoID(), result)

	case transaction.KindRefund, transaction.KindRollback:
		return s.applyReversal(ctx, scope, cmd, parsed, correlationID, now, w, result)

	default:
		// Inalcançável (ParseKind já validou); mantido para exaustividade.
		return fmt.Errorf("%w: unsupported kind %s", ports.ErrValidation, parsed.kind)
	}
}

// ensureInbox registra a mensagem na inbox e valida reentregas (§6.5/§10).
