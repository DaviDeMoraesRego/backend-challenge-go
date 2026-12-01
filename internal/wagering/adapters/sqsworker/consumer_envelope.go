package sqsworker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/service/sqs/types"
)

type messageEnvelope struct {
	MessageID  string      `json:"messageId"`
	Type       string      `json:"type"`
	OccurredAt time.Time   `json:"occurredAt"`
	Data       messageData `json:"data"`
}

// messageData é o corpo de negócio da mensagem.
type messageData struct {
	ProviderID                     string    `json:"providerId"`
	ExternalTransactionID          string    `json:"externalTransactionId"`
	IdempotencyKey                 string    `json:"idempotencyKey"`
	PlayerID                       string    `json:"playerId"`
	WalletID                       string    `json:"walletId"`
	RoundID                        string    `json:"roundId"`
	GameID                         string    `json:"gameId"`
	Kind                           string    `json:"kind"`
	Money                          moneyJSON `json:"money"`
	ReferenceExternalTransactionID string    `json:"referenceExternalTransactionId"`
}

// moneyJSON recebe valor e moeda como STRINGS (§5.1: dinheiro nunca em número).
type moneyJSON struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// parseEnvelope valida o essencial (estrutural); as regras de negócio ficam no caso de uso.
func parseEnvelope(body string) (messageEnvelope, error) {
	var envelope messageEnvelope
	if err := json.Unmarshal([]byte(body), &envelope); err != nil {
		return messageEnvelope{}, fmt.Errorf("envelope invalido: %w", err)
	}

	if envelope.MessageID == "" {
		return messageEnvelope{}, errors.New("envelope sem messageId (identidade duravel exigida pelo §10)")
	}
	if envelope.Data.IdempotencyKey == "" {
		return messageEnvelope{}, errors.New("data.idempotencyKey ausente (chave da idempotencia no SQS, §10)")
	}

	return envelope, nil
}

// hashOf = SHA-256 do corpo (hex). Detecta o cenário do §10: mesmo messageId com
// conteúdo DIFERENTE.
func hashOf(body string) string {
	sum := sha256.Sum256([]byte(body))
	return hex.EncodeToString(sum[:])
}

// receiveCount extrai ApproximateReceiveCount (entregas já feitas) — útil para DLQ.
func receiveCount(message types.Message) int {
	raw, ok := message.Attributes[string(types.MessageSystemAttributeNameApproximateReceiveCount)]
	if !ok {
		return 0
	}
	var count int
	if _, err := fmt.Sscanf(raw, "%d", &count); err != nil {
		return 0
	}
	return count
}

// sqsMessageID devolve o `MessageId` do BROKER (não o do envelope), útil para
// correlacionar com os logs do próprio SQS.
func sqsMessageID(message types.Message) string {
	if message.MessageId == nil {
		return ""
	}
	return *message.MessageId
}

// sleepWithContext espera `d` OU até o contexto ser cancelado. `time.Sleep` não é
// cancelável: durante o shutdown o worker ficaria preso até o fim da espera.
func sleepWithContext(ctx context.Context, d time.Duration) bool {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return false
	case <-timer.C:
		return true
	}
}
