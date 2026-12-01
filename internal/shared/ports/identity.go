package ports

// Scope é o mundo de acesso derivado da identidade autenticada (§2). Os valores
// casam com a claim `service_scope` do Keycloak (deploy/keycloak/realm-export.json).
type Scope string

const (
	// ScopeInternal: serviço interno. Acessa abertura de carteira e reconciliação.
	ScopeInternal Scope = "internal"

	// ScopeProvider: provedor de jogos. Acessa apenas as PRÓPRIAS transações.
	ScopeProvider Scope = "provider"
)

// Principal é a identidade autenticada. O `ProviderID` autorizado vem daqui, nunca
// do corpo da requisição — é o que impede o provedor A de agir como B, inclusive em
// replays (§2).
type Principal struct {
	Scope      Scope
	ProviderID string
}

func (p Principal) IsInternal() bool { return p.Scope == ScopeInternal }

func (p Principal) IsProvider() bool { return p.Scope == ScopeProvider }
