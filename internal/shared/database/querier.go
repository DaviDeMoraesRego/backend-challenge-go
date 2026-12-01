package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/ports"
)

// Querier é o mínimo que os repositórios precisam do driver (declarada onde é
// consumida; *pgxpool.Pool e pgx.Tx a satisfazem implicitamente). Exportada porque os
// adapters de cada feature (wallet, wagering) compartilham os mesmos repositórios de
// infraestrutura sem duplicar o acoplamento ao driver.
type Querier interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

// IgnoreMissingRow trata "sem linha" como resultado válido (ao contrário de MapError,
// que transforma ErrNoRows em ErrNotFound).
func IgnoreMissingRow(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	return MapError(err)
}

// RequireAffectedRow converte "nenhuma linha afetada" (RowsAffected() == 0) em
// ErrNotFound: para a aplicação, significa que o registro não existe.
func RequireAffectedRow(tag pgconn.CommandTag) error {
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("%w: no rows affected", ports.ErrNotFound)
	}
	return nil
}
