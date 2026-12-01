// Aliases para o kernel compartilhado de aplicação (identidade, relógio, gerador de
// ID e taxonomia de erros). A reexportação existe para que os arquivos do contexto
// `wagering` continuem falando apenas com o seu próprio pacote de portas: o valor e o
// tipo são os mesmos de `internal/shared/ports` (alias de tipo e das mesmas variáveis
// de erro), então `errors.Is` e as assinaturas entre camadas continuam compatíveis.
package ports

import sharedports "github.com/davidemoraesrego/backend-challenge-go/internal/shared/ports"

// Identidade autenticada (§2) — mesmo tipo do kernel compartilhado.
type (
	// Scope é o mundo de acesso derivado da identidade autenticada.
	Scope = sharedports.Scope

	// Principal é a identidade autenticada.
	Principal = sharedports.Principal

	// Clock abstrai o relógio para testes determinísticos.
	Clock = sharedports.Clock

	// IDGenerator abstrai a geração de identificadores.
	IDGenerator = sharedports.IDGenerator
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
