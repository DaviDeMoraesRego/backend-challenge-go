package transaction

import (
	"testing"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/money"
)

func TestComputePayloadHash(t *testing.T) {
	fields := CanonicalPayloadFields{
		ProviderID:            txProviderID,
		ExternalTransactionID: txExternalID,
		PlayerID:              txPlayerID,
		WalletID:              txWalletID,
		RoundID:               txRoundID,
		GameID:                txGameID,
		Kind:                  KindBet,
		Amount:                mustMoney(t, "25.00", money.BRL),
	}

	t.Run("deterministico", func(t *testing.T) {
		first, err := ComputePayloadHash(fields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		second, err := ComputePayloadHash(fields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		// HTTP e SQS compartilham esta função: o mesmo conteúdo gera o mesmo hash.
		if first != second {
			t.Errorf("hash nao deterministico: %q != %q", first, second)
		}
		if len(first.String()) != payloadHashHexLen {
			t.Errorf("hash length = %d, want %d", len(first.String()), payloadHashHexLen)
		}
	})

	t.Run("normalizacao_antes_do_hash", func(t *testing.T) {
		// "25", "25.0" e "25.00" representam o MESMO valor. Depois da
		// normalização do Money, produzem o MESMO hash (§9).
		variants := []string{"25", "25.0", "25.00"}
		var hashes []PayloadHash

		for _, amount := range variants {
			variant := fields
			variant.Amount = mustMoney(t, amount, money.BRL)

			hash, err := ComputePayloadHash(variant)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			hashes = append(hashes, hash)
		}

		for i := 1; i < len(hashes); i++ {
			if hashes[i] != hashes[0] {
				t.Errorf("variante %q gerou hash diferente: %q != %q", variants[i], hashes[i], hashes[0])
			}
		}
	})

	t.Run("conteudo_diferente_gera_hash_diferente", func(t *testing.T) {
		original, err := ComputePayloadHash(fields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// Mesma chave de idempotência, mas VALOR diferente -> conflito (§9).
		changed := fields
		changed.Amount = mustMoney(t, "25.01", money.BRL)

		divergent, err := ComputePayloadHash(changed)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if original == divergent {
			t.Errorf("conteudos diferentes nao podem gerar o mesmo hash")
		}
	})

	t.Run("golden_bytes", func(t *testing.T) {
		// GOLDEN: congela o JSON canônico — reordenar campos ou renomear uma tag quebra
		// este teste, protegendo a idempotência de operações já persistidas.
		payload, err := CanonicalPayload(fields)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		const want = `{"amount":"25.00","currency":"BRL","externalTransactionId":"transaction-123","gameId":"fortune-chimp","kind":"BET","playerId":"0192f28f-5dc0-7d58-bdb2-814ad6a0f4a1","providerId":"provider-a","referenceExternalTransactionId":"","roundId":"round-987","walletId":"0192f291-27dd-7d3f-8071-5f8685deef37"}`

		if string(payload) != want {
			t.Errorf("payload canonico divergiu.\n got: %s\nwant: %s", payload, want)
		}
	})
}

// TestFailureCodeClassification: distingue corrigíveis de definitivos e comprova que os
// dois códigos de saldo são diferentes (§7).
