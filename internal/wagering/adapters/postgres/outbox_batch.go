package postgres

import (
	"context"

	"github.com/davidemoraesrego/backend-challenge-go/internal/shared/database"
)

type batchBuilder struct {
	q       database.Querier
	queries []string
	args    [][]any
}

func (b *batchBuilder) add(ctx context.Context, query string, args ...any) {
	b.queries = append(b.queries, query)
	b.args = append(b.args, args)
}

func (b *batchBuilder) flush(ctx context.Context) error {
	// Execução sequencial, válida tanto para transação quanto para pool sem cast.
	for i, query := range b.queries {
		if _, err := b.q.Exec(ctx, query, b.args[i]...); err != nil {
			return database.MapError(err)
		}
	}
	return nil
}
