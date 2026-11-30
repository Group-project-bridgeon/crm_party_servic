package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	Port             string
	DatabaseURL      string
	Environment      string
	LogLevel         string
	ShutdownTimeout  time.Duration
	JWTPublicKeyPath string
	JWTIssuer        string
	JWTAudience      string
}

func Load() *Config {
	port := getEnv("PORT", "8080")
	if !strings.HasPrefix(port, ":") {
		port = ":" + port
	}

	databaseURL := getEnv(
		"DATABASE_URL",
		"postgres://postgres:postgres@localhost:5432/party?sslmode=disable",
	)

	environment := getEnv("ENV", "development")
	logLevel := getEnv("LOG_LEVEL", "INFO")

	shutdownTimeoutSecondsStr := getEnv("SHUTDOWN_TIMEOUT_SECONDS", "10")
	timeoutSec, err := strconv.Atoi(shutdownTimeoutSecondsStr)
	if err != nil || timeoutSec <= 0 {
		timeoutSec = 10
	}

	jwtPublicKeyPath := getEnv("JWT_PUBLIC_KEY_PATH", "/run/secrets/auth-jwt-public.pem")
	jwtIssuer := getEnv("JWT_ISSUER", "erp-auth")
	jwtAudience := getEnv("JWT_AUDIENCE", "erp-api")

	return &Config{
		Port:             port,
		DatabaseURL:      databaseURL,
		Environment:      environment,
		LogLevel:         logLevel,
		ShutdownTimeout:  time.Duration(timeoutSec) * time.Second,
		JWTPublicKeyPath: jwtPublicKeyPath,
		JWTIssuer:        jwtIssuer,
		JWTAudience:      jwtAudience,
	}
}

func getEnv(key, fallback string) string {
	val, exists := os.LookupEnv(key)
	if !exists || strings.TrimSpace(val) == "" {
		return fallback
	}
	return strings.TrimSpace(val)
}
