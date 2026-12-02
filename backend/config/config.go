package config

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// Config описывает настройки приложения, читаемые из переменных окружения.
type Config struct {
	HTTPAddr          string
	DatabaseURL       string
	CORSAllowedOrigin string
	SessionCookieName string
	SessionTTL        time.Duration
	CookieSecure      bool
	MCPEnabled        bool
	MCPAddr           string
	// TrustProxy — доверять заголовку X-Forwarded-For при определении IP клиента.
	// Включать только если приложение стоит за доверенным обратным прокси (nginx).
	TrustProxy bool
}

// FromEnv собирает конфигурацию из окружения с безопасными значениями по умолчанию.
func FromEnv() Config {
	return Config{
		HTTPAddr:          envOrDefault("HTTP_ADDR", ":8080"),
		DatabaseURL:       envOrDefault("DATABASE_URL", "postgres://notebynote:notebynote@localhost:5432/notebynote?sslmode=disable"),
		CORSAllowedOrigin: envOrDefault("CORS_ALLOWED_ORIGIN", "http://localhost:3000"),
		SessionCookieName: envOrDefault("SESSION_COOKIE_NAME", "notebynote_session"),
		SessionTTL:        durationOrDefault("SESSION_TTL", 7*24*time.Hour),
		CookieSecure:      !strings.EqualFold(os.Getenv("COOKIE_SECURE"), "false"),
		MCPEnabled:        strings.EqualFold(os.Getenv("MCP_ENABLED"), "true"),
		MCPAddr:           envOrDefault("MCP_ADDR", "127.0.0.1:8082"),
		TrustProxy:        strings.EqualFold(os.Getenv("TRUST_PROXY"), "true"),
	}
}

func envOrDefault(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func durationOrDefault(key string, fallback time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return fallback
	}
	if d, err := time.ParseDuration(v); err == nil {
		return d
	}
	if seconds, err := strconv.Atoi(v); err == nil {
		return time.Duration(seconds) * time.Second
	}
	return fallback
}
