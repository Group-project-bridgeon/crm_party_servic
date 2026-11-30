// Package security implements RS256 JWT verification according to the platform Auth contract.
package security

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MaxAccessTokenLifetime defines the maximum allowed access token duration (15m).
const MaxAccessTokenLifetime = 15 * time.Minute

var (
	// ErrInvalidToken is returned when token syntax, signature, or claims fail validation.
	ErrInvalidToken = errors.New("invalid access token")
	// ErrExpiredToken is returned strictly when a token with a valid signature has expired.
	ErrExpiredToken = errors.New("token has expired")
)

// Claims represents the platform JWT claims payload.
type Claims struct {
	UserID       uuid.UUID `json:"user_id"`
	Email        string    `json:"email"`
	TokenVersion *int32    `json:"token_version"`
	Permissions  []string  `json:"permissions"`
	Issuer       string    `json:"iss"`
	Subject      string    `json:"sub"`
	Audience     any       `json:"aud"`
	ExpiresAt    *int64    `json:"exp"`
	NotBefore    *int64    `json:"nbf"`
	IssuedAt     *int64    `json:"iat"`
}

// HasAudience checks if target audience is contained in the audience claim.
func (c *Claims) HasAudience(target string) bool {
	switch v := c.Audience.(type) {
	case string:
		return v == target
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && s == target {
				return true
			}
		}
	case []string:
		for _, s := range v {
			if s == target {
				return true
			}
		}
	}
	return false
}

// Verifier encapsulates the RSA public key, issuer, and audience for verifying tokens.
type Verifier struct {
	key      *rsa.PublicKey
	issuer   string
	audience string
}

// Load reads and parses an RSA public key PEM from file, returning a configured Verifier.
func Load(path, issuer, audience string) (*Verifier, error) {
	if strings.TrimSpace(path) == "" || strings.TrimSpace(issuer) == "" || issuer != strings.TrimSpace(issuer) || strings.TrimSpace(audience) == "" || audience != strings.TrimSpace(audience) {
		return nil, errors.New("JWT_PUBLIC_KEY_PATH, JWT_ISSUER and JWT_AUDIENCE are required without blank values or surrounding issuer/audience whitespace")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, errors.New("cannot read JWT public key: " + err.Error())
	}
	return LoadFromBytes(data, issuer, audience)
}

// LoadFromBytes decodes a PEM block containing an RSA public key.
func LoadFromBytes(data []byte, issuer, audience string) (*Verifier, error) {
	if strings.TrimSpace(issuer) == "" || issuer != strings.TrimSpace(issuer) || strings.TrimSpace(audience) == "" || audience != strings.TrimSpace(audience) {
		return nil, errors.New("JWT issuer and audience are required without blank values or surrounding issuer/audience whitespace")
	}
	block, rest := pem.Decode(data)
	if block == nil || len(strings.TrimSpace(string(rest))) != 0 || len(block.Headers) != 0 {
		return nil, errors.New("JWT public key must contain a single public PEM block")
	}
	if !strings.HasPrefix(strings.TrimSpace(string(data)), "-----BEGIN "+block.Type+"-----") {
		return nil, errors.New("unexpected content before JWT public key")
	}
	var key *rsa.PublicKey
	switch block.Type {
	case "PUBLIC KEY":
		parsed, parseErr := x509.ParsePKIXPublicKey(block.Bytes)
		if parseErr == nil {
			key, _ = parsed.(*rsa.PublicKey)
		}
	case "RSA PUBLIC KEY":
		key, _ = x509.ParsePKCS1PublicKey(block.Bytes)
	default:
		return nil, errors.New("unsupported key type, must be PUBLIC KEY or RSA PUBLIC KEY")
	}
	return NewVerifier(key, issuer, audience)
}

// NewVerifier initializes a Verifier with an already-parsed RSA public key.
func NewVerifier(key *rsa.PublicKey, issuer, audience string) (*Verifier, error) {
	if strings.TrimSpace(issuer) == "" || issuer != strings.TrimSpace(issuer) || strings.TrimSpace(audience) == "" || audience != strings.TrimSpace(audience) {
		return nil, errors.New("JWT issuer and audience are required without blank values or surrounding issuer/audience whitespace")
	}
	if key == nil || key.N == nil || key.N.BitLen() < 2048 || key.N.Sign() <= 0 || key.N.Bit(0) == 0 || key.E < 3 || key.E%2 == 0 {
		return nil, errors.New("JWT public key must be RSA with at least 2048 bits")
	}
	return &Verifier{key: key, issuer: issuer, audience: audience}, nil
}

func decodeBase64URL(s string) ([]byte, error) {
	s = strings.TrimRight(s, "=")
	return base64.RawURLEncoding.DecodeString(s)
}

// Verify validates the RS256 JWT string and returns parsed Claims.
func (v *Verifier) Verify(raw string) (*Claims, error) {
	if v == nil || v.key == nil {
		return nil, ErrInvalidToken
	}
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return nil, ErrInvalidToken
	}

	// 1. Decode and check header
	headerBytes, err := decodeBase64URL(parts[0])
	if err != nil {
		return nil, ErrInvalidToken
	}
	var header struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
	}
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, ErrInvalidToken
	}
	if header.Alg != "RS256" {
		return nil, ErrInvalidToken
	}

	// 2. Decode signature and verify RS256 signature
	sigBytes, err := decodeBase64URL(parts[2])
	if err != nil {
		return nil, ErrInvalidToken
	}
	signingString := parts[0] + "." + parts[1]
	hasher := sha256.New()
	hasher.Write([]byte(signingString))
	hashed := hasher.Sum(nil)
	if err := rsa.VerifyPKCS1v15(v.key, crypto.SHA256, hashed, sigBytes); err != nil {
		return nil, ErrInvalidToken
	}

	// 3. Decode and parse payload
	payloadBytes, err := decodeBase64URL(parts[1])
	if err != nil {
		return nil, ErrInvalidToken
	}

	// Verify absence of forbidden fields
	var rawFields map[string]json.RawMessage
	if err := json.Unmarshal(payloadBytes, &rawFields); err != nil {
		return nil, ErrInvalidToken
	}
	if _, ok := rawFields["token_kind"]; ok {
		return nil, ErrInvalidToken
	}
	if _, ok := rawFields["client_id"]; ok {
		return nil, ErrInvalidToken
	}

	// Verify token_version exists and is non-negative
	tvMsg, ok := rawFields["token_version"]
	if !ok {
		return nil, ErrInvalidToken
	}
	var tv *int32
	if err := json.Unmarshal(tvMsg, &tv); err != nil || tv == nil || *tv < 0 {
		return nil, ErrInvalidToken
	}

	// NumericDate must be a JSON number
	for _, name := range []string{"iat", "nbf", "exp"} {
		msg, ok := rawFields[name]
		if !ok {
			return nil, ErrInvalidToken
		}
		var num any
		if err := json.Unmarshal(msg, &num); err != nil {
			return nil, ErrInvalidToken
		}
		if _, ok := num.(float64); !ok {
			return nil, ErrInvalidToken
		}
	}

	var claims Claims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, ErrInvalidToken
	}

	// Identity checks
	if claims.UserID == uuid.Nil || claims.Subject != claims.UserID.String() {
		return nil, ErrInvalidToken
	}
	if claims.Permissions == nil {
		return nil, ErrInvalidToken
	}
	for _, p := range claims.Permissions {
		pParts := strings.Split(p, ":")
		if len(pParts) != 2 || pParts[0] == "" || pParts[1] == "" || strings.TrimSpace(pParts[0]) != pParts[0] || strings.TrimSpace(pParts[1]) != pParts[1] || strings.Contains(p, "*") {
			return nil, ErrInvalidToken
		}
	}

	// Issuer check
	if claims.Issuer != v.issuer {
		return nil, ErrInvalidToken
	}

	// Audience check
	if !claims.HasAudience(v.audience) {
		return nil, ErrInvalidToken
	}

	// Temporal integrity
	if claims.IssuedAt == nil || claims.NotBefore == nil || claims.ExpiresAt == nil {
		return nil, ErrInvalidToken
	}
	iat := time.Unix(*claims.IssuedAt, 0)
	nbf := time.Unix(*claims.NotBefore, 0)
	exp := time.Unix(*claims.ExpiresAt, 0)

	if !exp.After(iat) || nbf.Before(iat) || !exp.After(nbf) || exp.Sub(iat) > MaxAccessTokenLifetime {
		return nil, ErrInvalidToken
	}

	now := time.Now().UTC()
	if now.Before(nbf) {
		return nil, ErrInvalidToken
	}
	if !exp.After(now) {
		return nil, ErrExpiredToken
	}

	return &claims, nil
}
