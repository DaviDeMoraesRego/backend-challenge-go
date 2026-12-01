package ports

import (
	"context"
	"time"
)

// Clock abstrai o relógio para testes determinísticos (backoff e TTL dependem do
// instante) e para o caso de uso usar o mesmo `now` na carteira, ledger e eventos.
type Clock interface {
	Now() time.Time
}

// IDGenerator abstrai a geração de identificadores (UUIDv7 no adapter), mantendo o
// domínio sem dependências externas.
type IDGenerator interface {
	// NewID devolve um identificador textual novo e estável.
	NewID(ctx context.Context) (string, error)
}
