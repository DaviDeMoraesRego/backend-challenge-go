// Mapa de status (contrato do §9): 201 carteira criada; 200 operação concluída
// (PROCESSED/REJECTED); 202 aguardando referência (PENDING_REFERENCE); 400 requisição
// malformada; 401 credencial inválida; 403 sem permissão (§2); 404 inexistente;
// 409 conflito de idempotência/unicidade (§9); 422 conteúdo inválido; 500 inesperado;
// 503 dependência indisponível (RETRY). Este adapter não valida regra de negócio — só
// decodifica, delega à porta e serializa; validar aqui duplicaria o caso de uso.
package httpapi

import (
	"log/slog"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/metrics"
	"github.com/davidemoraesrego/backend-challenge-go/internal/wagering/ports"
	walletports "github.com/davidemoraesrego/backend-challenge-go/internal/wallet/ports"
)

// Handlers reúne as portas inbound que a API expõe.
type Handlers struct {
	openWallet     ports.OpenWallet
	placeOperation ports.PlaceWagerOperation
	getWallet      walletports.GetWallet
	getLedger      walletports.GetWalletLedger
	getTransaction ports.GetWagerTransaction
	getByExternal  ports.GetWagerTransactionByExternalID
	reconcile      walletports.ReconcileWallet
	logger         *slog.Logger
	// collector registra métricas de negócio (§12): replays, conflitos e divergências
	// de reconciliação — não deriváveis do middleware, só do ponto da decisão.
	collector *metrics.Metrics
}

func NewHandlers(
	openWallet ports.OpenWallet,
	placeOperation ports.PlaceWagerOperation,
	getWallet walletports.GetWallet,
	getLedger walletports.GetWalletLedger,
	getTransaction ports.GetWagerTransaction,
	getByExternal ports.GetWagerTransactionByExternalID,
	reconcile walletports.ReconcileWallet,
	logger *slog.Logger,
	collector *metrics.Metrics,
) *Handlers {
	if logger == nil {
		logger = slog.Default()
	}
	if collector == nil {
		collector = metrics.New()
	}
	return &Handlers{
		openWallet:     openWallet,
		placeOperation: placeOperation,
		getWallet:      getWallet,
		getLedger:      getLedger,
		getTransaction: getTransaction,
		getByExternal:  getByExternal,
		reconcile:      reconcile,
		logger:         logger,
		collector:      collector,
	}
}
