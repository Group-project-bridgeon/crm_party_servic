package security_test

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/group-project/crm_party_service/internal/security"
)

func generateRSAKey(t *testing.T, bits int) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, bits)
	if err != nil {
		t.Fatalf("failed to generate rsa key: %v", err)
	}
	return key
}

func signJWT(t *testing.T, priv *rsa.PrivateKey, header map[string]any, payload map[string]any) string {
	t.Helper()
	hBytes, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header failed: %v", err)
	}
	pBytes, err := json.Marshal(payload)
	if err != nil {
		t.Fatalf("marshal payload failed: %v", err)
	}

	hB64 := base64.RawURLEncoding.EncodeToString(hBytes)
	pB64 := base64.RawURLEncoding.EncodeToString(pBytes)
	signingInput := hB64 + "." + pB64

	hasher := sha256.New()
	hasher.Write([]byte(signingInput))
	digest := hasher.Sum(nil)

	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, digest)
	if err != nil {
		t.Fatalf("sign failed: %v", err)
	}
	sigB64 := base64.RawURLEncoding.EncodeToString(sig)

	return signingInput + "." + sigB64
}

func validClaimsMap(userID uuid.UUID) map[string]any {
	now := time.Now().UTC()
	tv := int32(0)
	return map[string]any{
		"user_id":       userID.String(),
		"email":         "user@example.com",
		"token_version": tv,
		"permissions":   []string{"party.parties:read", "party.customers:create"},
		"iss":           "erp-auth",
		"sub":           userID.String(),
		"aud":           []string{"erp-api"},
		"iat":           now.Unix(),
		"nbf":           now.Unix(),
		"exp":           now.Add(10 * time.Minute).Unix(),
	}
}

func TestVerifier_ValidToken(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, err := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")
	if err != nil {
		t.Fatalf("unexpected NewVerifier error: %v", err)
	}

	userID := uuid.New()
	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, validClaimsMap(userID))

	claims, err := verifier.Verify(token)
	if err != nil {
		t.Fatalf("expected valid token, got: %v", err)
	}

	if claims.UserID != userID {
		t.Errorf("expected user_id %s, got %s", userID, claims.UserID)
	}
	if claims.Issuer != "erp-auth" {
		t.Errorf("expected issuer erp-auth, got %s", claims.Issuer)
	}
	if len(claims.Permissions) != 2 {
		t.Errorf("expected 2 permissions, got %d", len(claims.Permissions))
	}
}

func TestVerifier_AudienceStringFormat(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, err := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	claims := validClaimsMap(uuid.New())
	claims["aud"] = "erp-api" // single string instead of slice
	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)

	_, err = verifier.Verify(token)
	if err != nil {
		t.Fatalf("expected valid token for single audience string, got: %v", err)
	}
}

func TestVerifier_AlgorithmRejection(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, err := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")
	if err != nil {
		t.Fatal(err)
	}

	claims := validClaimsMap(uuid.New())
	token := signJWT(t, key, map[string]any{"alg": "HS256", "typ": "JWT"}, claims)

	_, err = verifier.Verify(token)
	if err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for HS256 alg, got: %v", err)
	}
}

func TestVerifier_WrongSigningKey(t *testing.T) {
	key1 := generateRSAKey(t, 2048)
	key2 := generateRSAKey(t, 2048)

	verifier, _ := security.NewVerifier(&key1.PublicKey, "erp-auth", "erp-api")
	token := signJWT(t, key2, map[string]any{"alg": "RS256", "typ": "JWT"}, validClaimsMap(uuid.New()))

	_, err := verifier.Verify(token)
	if err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for wrong signature key, got: %v", err)
	}
}

func TestVerifier_ExpiredToken(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	claims := validClaimsMap(uuid.New())
	past := time.Now().UTC().Add(-5 * time.Minute)
	claims["iat"] = past.Add(-10 * time.Minute).Unix()
	claims["nbf"] = past.Add(-10 * time.Minute).Unix()
	claims["exp"] = past.Unix()

	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)

	_, err := verifier.Verify(token)
	if err != security.ErrExpiredToken {
		t.Fatalf("expected ErrExpiredToken, got: %v", err)
	}
}

func TestVerifier_ExpiredTokenBadSignatureNotMaskedAsExpired(t *testing.T) {
	key1 := generateRSAKey(t, 2048)
	key2 := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key1.PublicKey, "erp-auth", "erp-api")

	claims := validClaimsMap(uuid.New())
	past := time.Now().UTC().Add(-5 * time.Minute)
	claims["iat"] = past.Add(-10 * time.Minute).Unix()
	claims["nbf"] = past.Add(-10 * time.Minute).Unix()
	claims["exp"] = past.Unix()

	// Signed with key2 (bad signature)
	token := signJWT(t, key2, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)

	_, err := verifier.Verify(token)
	if err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for bad signature on expired token, got: %v", err)
	}
}

func TestVerifier_LifetimeExceeds15Minutes(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	claims := validClaimsMap(uuid.New())
	now := time.Now().UTC()
	claims["iat"] = now.Unix()
	claims["nbf"] = now.Unix()
	claims["exp"] = now.Add(16 * time.Minute).Unix()

	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)

	_, err := verifier.Verify(token)
	if err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for token lifetime > 15m, got: %v", err)
	}
}

func TestVerifier_TokenBeforeNotBefore(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	claims := validClaimsMap(uuid.New())
	future := time.Now().UTC().Add(5 * time.Minute)
	claims["nbf"] = future.Unix()

	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)

	_, err := verifier.Verify(token)
	if err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for nbf in future, got: %v", err)
	}
}

func TestVerifier_IssuerAudienceMismatch(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	// Wrong issuer
	claims1 := validClaimsMap(uuid.New())
	claims1["iss"] = "other-auth"
	token1 := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims1)
	if _, err := verifier.Verify(token1); err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for wrong issuer, got: %v", err)
	}

	// Wrong audience
	claims2 := validClaimsMap(uuid.New())
	claims2["aud"] = []string{"other-api"}
	token2 := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims2)
	if _, err := verifier.Verify(token2); err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for wrong audience, got: %v", err)
	}
}

func TestVerifier_ForbiddenClaims(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	// token_kind present
	claims1 := validClaimsMap(uuid.New())
	claims1["token_kind"] = "refresh"
	token1 := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims1)
	if _, err := verifier.Verify(token1); err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for token_kind presence, got: %v", err)
	}

	// client_id present
	claims2 := validClaimsMap(uuid.New())
	claims2["client_id"] = "client-app"
	token2 := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims2)
	if _, err := verifier.Verify(token2); err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for client_id presence, got: %v", err)
	}
}

func TestVerifier_NumericDateIntegrity(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	// exp as string instead of numeric date
	claims := validClaimsMap(uuid.New())
	claims["exp"] = "1730000000"
	token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)
	if _, err := verifier.Verify(token); err != security.ErrInvalidToken {
		t.Fatalf("expected ErrInvalidToken for string exp, got: %v", err)
	}
}

func TestVerifier_PermissionFormatting(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	badPermissions := [][]string{
		{"invalid"},
		{""},
		{"party:read:extra"},
		{"party.customers: "},
		{" party.customers:read"},
		{"party.*:read"},
	}

	for _, perms := range badPermissions {
		claims := validClaimsMap(uuid.New())
		claims["permissions"] = perms
		token := signJWT(t, key, map[string]any{"alg": "RS256", "typ": "JWT"}, claims)
		if _, err := verifier.Verify(token); err != security.ErrInvalidToken {
			t.Fatalf("expected ErrInvalidToken for invalid permissions format %v, got: %v", perms, err)
		}
	}
}

func TestVerifier_MalformedTokens(t *testing.T) {
	key := generateRSAKey(t, 2048)
	verifier, _ := security.NewVerifier(&key.PublicKey, "erp-auth", "erp-api")

	malformed := []string{
		"",
		"not-a-jwt",
		"a.b",
		"a.b.c.d",
		"invalid-base64.invalid-base64.invalid-base64",
	}

	for _, m := range malformed {
		if _, err := verifier.Verify(m); err != security.ErrInvalidToken {
			t.Errorf("expected ErrInvalidToken for %q, got: %v", m, err)
		}
	}
}

func TestLoad_PublicKeyHandling(t *testing.T) {
	key := generateRSAKey(t, 2048)
	pubASN1, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{
		Type:  "PUBLIC KEY",
		Bytes: pubASN1,
	})

	tmpDir := t.TempDir()
	pubPath := filepath.Join(tmpDir, "public.pem")
	if err := os.WriteFile(pubPath, pemBytes, 0600); err != nil {
		t.Fatal(err)
	}

	// 1. Success
	verifier, err := security.Load(pubPath, "erp-auth", "erp-api")
	if err != nil {
		t.Fatalf("failed to load public key: %v", err)
	}
	if verifier == nil {
		t.Fatal("expected non-nil verifier")
	}

	// 2. Missing file
	if _, err := security.Load(filepath.Join(tmpDir, "missing.pem"), "erp-auth", "erp-api"); err == nil {
		t.Fatal("expected error for missing key file")
	}

	// 3. Blank params
	if _, err := security.Load("", "erp-auth", "erp-api"); err == nil {
		t.Fatal("expected error for blank path")
	}
	if _, err := security.Load(pubPath, " erp-auth", "erp-api"); err == nil {
		t.Fatal("expected error for whitespace in issuer")
	}

	// 4. Key size < 2048 rejected
	smallKey := generateRSAKey(t, 1024)
	if _, err := security.NewVerifier(&smallKey.PublicKey, "erp-auth", "erp-api"); err == nil {
		t.Fatal("expected error for <2048 bit key")
	}
}
