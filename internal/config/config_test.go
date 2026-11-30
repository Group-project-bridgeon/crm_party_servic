package config

import (
	"os"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	os.Unsetenv("PORT")
	os.Unsetenv("DATABASE_URL")
	os.Unsetenv("ENV")
	os.Unsetenv("LOG_LEVEL")
	os.Unsetenv("SHUTDOWN_TIMEOUT_SECONDS")
	os.Unsetenv("JWT_PUBLIC_KEY_PATH")
	os.Unsetenv("JWT_ISSUER")
	os.Unsetenv("JWT_AUDIENCE")

	cfg := Load()

	if cfg.Port != ":8080" {
		t.Fatalf("expected :8080, got %s", cfg.Port)
	}

	if cfg.Environment != "development" {
		t.Fatalf("expected development, got %s", cfg.Environment)
	}

	if cfg.LogLevel != "INFO" {
		t.Fatalf("expected INFO, got %s", cfg.LogLevel)
	}

	if cfg.DatabaseURL == "" {
		t.Fatal("expected default DatabaseURL to be non-empty")
	}

	if cfg.ShutdownTimeout != 10*time.Second {
		t.Fatalf("expected default 10s shutdown timeout, got %v", cfg.ShutdownTimeout)
	}

	if cfg.JWTPublicKeyPath != "/run/secrets/auth-jwt-public.pem" {
		t.Fatalf("expected default JWTPublicKeyPath, got %s", cfg.JWTPublicKeyPath)
	}

	if cfg.JWTIssuer != "erp-auth" {
		t.Fatalf("expected default JWTIssuer erp-auth, got %s", cfg.JWTIssuer)
	}

	if cfg.JWTAudience != "erp-api" {
		t.Fatalf("expected default JWTAudience erp-api, got %s", cfg.JWTAudience)
	}
}

func TestLoad_CustomEnv(t *testing.T) {
	os.Setenv("PORT", "3000")
	os.Setenv("DATABASE_URL", "postgres://custom:custom@localhost:5432/custom_db")
	os.Setenv("ENV", "production")
	os.Setenv("LOG_LEVEL", "DEBUG")
	os.Setenv("SHUTDOWN_TIMEOUT_SECONDS", "25")
	os.Setenv("JWT_PUBLIC_KEY_PATH", "/custom/path/key.pem")
	os.Setenv("JWT_ISSUER", "custom-auth")
	os.Setenv("JWT_AUDIENCE", "custom-api")
	defer func() {
		os.Unsetenv("PORT")
		os.Unsetenv("DATABASE_URL")
		os.Unsetenv("ENV")
		os.Unsetenv("LOG_LEVEL")
		os.Unsetenv("SHUTDOWN_TIMEOUT_SECONDS")
		os.Unsetenv("JWT_PUBLIC_KEY_PATH")
		os.Unsetenv("JWT_ISSUER")
		os.Unsetenv("JWT_AUDIENCE")
	}()

	cfg := Load()

	if cfg.Port != ":3000" {
		t.Fatalf("expected :3000, got %s", cfg.Port)
	}

	if cfg.Environment != "production" {
		t.Fatalf("expected production, got %s", cfg.Environment)
	}

	if cfg.LogLevel != "DEBUG" {
		t.Fatalf("expected DEBUG, got %s", cfg.LogLevel)
	}

	if cfg.DatabaseURL != "postgres://custom:custom@localhost:5432/custom_db" {
		t.Fatalf("expected custom db url, got %s", cfg.DatabaseURL)
	}

	if cfg.ShutdownTimeout != 25*time.Second {
		t.Fatalf("expected 25s shutdown timeout, got %v", cfg.ShutdownTimeout)
	}

	if cfg.JWTPublicKeyPath != "/custom/path/key.pem" {
		t.Fatalf("expected /custom/path/key.pem, got %s", cfg.JWTPublicKeyPath)
	}

	if cfg.JWTIssuer != "custom-auth" {
		t.Fatalf("expected custom-auth, got %s", cfg.JWTIssuer)
	}

	if cfg.JWTAudience != "custom-api" {
		t.Fatalf("expected custom-api, got %s", cfg.JWTAudience)
	}
}
