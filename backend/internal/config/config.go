package config

import (
	"os"
	"strings"
)

// Config đọc cấu hình từ environment (do docker-compose/.env cung cấp).
type Config struct {
	AppPort           string
	DBHost            string
	DBPort            string
	DBUser            string
	DBPassword        string
	DBName            string
	ClerkJWKSURL      string
	ClerkIssuer       string
	RedisAddr         string
	WAQIToken         string
	WAQIBaseURL       string
	CORSAllowedOrigin string
	ResendAPIKey      string
	ResendFromEmail   string
	ResendBaseURL     string
	VAPIDPublicKey    string
	VAPIDPrivateKey   string
	VAPIDSubject      string
}

func Load() Config {
	redisAddr := env("REDIS_ADDR", env("REDIS_HOST", "localhost")+":"+env("REDIS_PORT", "6379"))
	clerkJWKSURL := strings.TrimSpace(os.Getenv("CLERK_JWKS_URL"))
	clerkIssuer := strings.TrimSpace(os.Getenv("CLERK_ISSUER"))
	if clerkIssuer == "" && clerkJWKSURL != "" {
		clerkIssuer = strings.TrimSuffix(clerkJWKSURL, "/.well-known/jwks.json")
	}
	return Config{
		AppPort:           env("APP_PORT", "8000"),
		DBHost:            env("DB_HOST", "localhost"),
		DBPort:            env("DB_PORT", "5432"),
		DBUser:            env("DB_USER", "admin"),
		DBPassword:        env("DB_PASSWORD", "admin"),
		DBName:            env("DB_NAME", "aqi"),
		ClerkJWKSURL:      clerkJWKSURL,
		ClerkIssuer:       clerkIssuer,
		RedisAddr:         redisAddr,
		WAQIToken:         env("WAQI_API_TOKEN", ""),
		WAQIBaseURL:       env("WAQI_BASE_URL", "https://api.waqi.info"),
		CORSAllowedOrigin: env("CORS_ALLOWED_ORIGIN", "http://localhost:3000,http://127.0.0.1:3000"),
		ResendAPIKey:      env("RESEND_API_KEY", ""),
		ResendFromEmail:   env("RESEND_FROM_EMAIL", "AQI Health Monitor <onboarding@resend.dev>"),
		ResendBaseURL:     env("RESEND_BASE_URL", "https://api.resend.com"),
		VAPIDPublicKey:    env("VAPID_PUBLIC_KEY", ""),
		VAPIDPrivateKey:   env("VAPID_PRIVATE_KEY", ""),
		VAPIDSubject:      env("VAPID_SUBJECT", "mailto:alerts@aqi-health-monitor.local"),
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
