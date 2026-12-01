// Aliases para o kernel compartilhado de aplicação. A carteira é o agregado base do
// serviço: seus contratos precisam falar de identidade autenticada e da taxonomia de
// erros sem depender do contexto `wagering` (o que criaria ciclo de importação). Por
// isso os aliases apontam para `internal/shared/ports` — mesmo tipo e mesmas variáveis
// de erro, então `errors.Is` continua funcionando entre as camadas.
package ports

import sharedports "github.com/davidemoraesrego/backend-challenge-go/internal/shared/ports"

type (
	// Scope é o mundo de acesso derivado da identidade autenticada.
	Scope = sharedports.Scope

	// Principal é a identidade autenticada.
	Principal = sharedports.Principal
)

const (
	// ScopeInternal: serviço interno.
	ScopeInternal = sharedports.ScopeInternal

	// ScopeProvider: provedor de jogos.
	ScopeProvider = sharedports.ScopeProvider
)

// Taxonomia de erros da fronteira de aplicação (ver internal/shared/ports/errors.go).
var (
	// ErrValidation -> 400/422.
	ErrValidation = sharedports.ErrValidation

	// ErrForbidden -> 403.
	ErrForbidden = sharedports.ErrForbidden

	// ErrNotFound -> 404.
	ErrNotFound = sharedports.ErrNotFound

	// ErrAlreadyExists: violação de unicidade.
	ErrAlreadyExists = sharedports.ErrAlreadyExists

	// ErrConflict: conflito que não é de unicidade.
	ErrConflict = sharedports.ErrConflict

	// ErrUnavailable: banco ou broker indisponível.
	ErrUnavailable = sharedports.ErrUnavailable
)
