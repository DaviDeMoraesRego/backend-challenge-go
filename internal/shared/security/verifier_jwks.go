package security

import (
	"crypto/rsa"
	"encoding/base64"
	"errors"
	"fmt"
	"math/big"

	"github.com/golang-jwt/jwt/v5"
)

type jwksDocument struct {
	Keys []jwk `json:"keys"`
}

// jwk é uma chave no formato JSON Web Key.
type jwk struct {
	Kty string `json:"kty"` // "RSA"
	Kid string `json:"kid"` // identificador usado no cabeçalho do JWT
	Use string `json:"use"` // "sig"
	N   string `json:"n"`   // módulo, base64url
	E   string `json:"e"`   // expoente público, base64url
}

// toRSAPublicKey converte o JWK em *rsa.PublicKey.
func (k jwk) toRSAPublicKey() (*rsa.PublicKey, error) {
	if k.Kty != "RSA" {
		return nil, fmt.Errorf("keycloak: unsupported key type %q", k.Kty)
	}
	if k.N == "" || k.E == "" {
		return nil, errors.New("keycloak: JWK missing modulus or exponent")
	}

	// JWK usa base64url sem padding.
	modulusBytes, err := base64.RawURLEncoding.DecodeString(k.N)
	if err != nil {
		return nil, fmt.Errorf("keycloak: invalid modulus: %w", err)
	}
	exponentBytes, err := base64.RawURLEncoding.DecodeString(k.E)
	if err != nil {
		return nil, fmt.Errorf("keycloak: invalid exponent: %w", err)
	}

	// O expoente ocupa poucos bytes (65537 é o habitual); acumulamos num int.
	var exponent int
	for _, b := range exponentBytes {
		exponent = exponent<<8 | int(b)
	}
	if exponent <= 0 {
		return nil, errors.New("keycloak: invalid RSA exponent")
	}

	return &rsa.PublicKey{
		N: new(big.Int).SetBytes(modulusBytes),
		E: exponent,
	}, nil
}

// claimString lê uma claim textual, tolerando ausência.
func claimString(claims jwt.MapClaims, name string) string {
	value, ok := claims[name].(string)
	if !ok {
		return ""
	}
	return value
}
