package config

import (
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/joho/godotenv"
)

type Config struct {
	AppEnv              string
	AppPort             string
	DatabaseURL         string
	RedisURL            string
	DatasetsDir         string
	GroqAPIKey          string
	GroqBaseURL         string
	GroqModel           string
	GroqTimeout         time.Duration
	EarlyWarningAIURL   string
	EarlyWarningTimeout time.Duration
	JWTSecret           string
	JWTExpiry           time.Duration
	JWTIssuer           string
	JWTAudience         string
	RefreshTokenExpiry  time.Duration
	ResetTokenExpiry    time.Duration
	CORSOrigins         []string
	TrustedProxies      []string
	FrontendURL         string

	CookieSecure   bool
	CookieDomain   string
	CookieSameSite string

	SMTPHost     string
	SMTPPort     int
	SMTPUsername string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      string

	GoogleClientID     string
	GoogleClientSecret string
	GoogleRedirectURL  string

	EnableSwagger bool
}

func Load() (*Config, error) {
	// .env.local holds developer secrets and is gitignored. Load it first so
	// its values win over the shared defaults in .env. Neither file overrides
	// variables already exported by the process environment.
	_ = godotenv.Load(".env.local")
	_ = godotenv.Load()

	appEnv := getEnv("APP_ENV", "development")
	appPort := getEnv("APP_PORT", "8080")
	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	redisURL := getEnv("REDIS_URL", "redis://localhost:6379/0")
	datasetsDir := getEnv("DATASETS_DIR", "data/datasets")

	groqAPIKey := os.Getenv("GROQ_API_KEY")
	groqBaseURL := getEnv("GROQ_BASE_URL", "https://api.groq.com/openai/v1")
	groqModel := getEnv("GROQ_MODEL", "qwen/qwen3.8-27b")
	groqTimeout, err := time.ParseDuration(getEnv("GROQ_TIMEOUT", "20s"))
	if err != nil {
		return nil, fmt.Errorf("invalid GROQ_TIMEOUT: %w", err)
	}

	ewURL := os.Getenv("EARLY_WARNING_AI_URL")
	ewTimeout, err := time.ParseDuration(getEnv("EARLY_WARNING_AI_TIMEOUT", "5s"))
	if err != nil {
		return nil, fmt.Errorf("invalid EARLY_WARNING_AI_TIMEOUT: %w", err)
	}

	jwtSecret := getEnv("JWT_SECRET", "dev-insecure-secret-change-me")
	if appEnv == "production" {
		if jwtSecret == "" || jwtSecret == "dev-insecure-secret-change-me" || len(jwtSecret) < 32 {
			return nil, fmt.Errorf("JWT_SECRET must be set to a random value of at least 32 characters in production")
		}
	}

	jwtExpiry, err := time.ParseDuration(getEnv("JWT_EXPIRY", "15m"))
	if err != nil {
		return nil, fmt.Errorf("invalid JWT_EXPIRY: %w", err)
	}

	refreshExpiry, err := time.ParseDuration(getEnv("REFRESH_TOKEN_EXPIRY", "168h"))
	if err != nil {
		return nil, fmt.Errorf("invalid REFRESH_TOKEN_EXPIRY: %w", err)
	}

	resetExpiry, err := time.ParseDuration(getEnv("RESET_TOKEN_EXPIRY", "30m"))
	if err != nil {
		return nil, fmt.Errorf("invalid RESET_TOKEN_EXPIRY: %w", err)
	}

	rawOrigins := getEnv("CORS_ORIGINS", "http://localhost:3000,http://localhost:5173")
	origins := splitCSV(rawOrigins)
	trustedProxies := splitCSV(os.Getenv("TRUSTED_PROXIES"))

	frontendURL := strings.TrimRight(getEnv("FRONTEND_URL", "http://localhost:5173"), "/")
	if _, err := parseHTTPURL(frontendURL); err != nil {
		return nil, fmt.Errorf("invalid FRONTEND_URL: %w", err)
	}

	cookieSecure, err := parseBool(getEnv("COOKIE_SECURE", strconv.FormatBool(appEnv == "production")))
	if err != nil {
		return nil, fmt.Errorf("invalid COOKIE_SECURE: %w", err)
	}
	cookieSameSite := strings.ToLower(getEnv("COOKIE_SAME_SITE", "lax"))
	switch cookieSameSite {
	case "lax", "strict", "none":
	default:
		return nil, fmt.Errorf("COOKIE_SAME_SITE must be lax, strict, or none")
	}
	if cookieSameSite == "none" && !cookieSecure {
		return nil, fmt.Errorf("COOKIE_SECURE must be true when COOKIE_SAME_SITE=none")
	}

	smtpPort, err := strconv.Atoi(getEnv("SMTP_PORT", "1025"))
	if err != nil || smtpPort < 1 || smtpPort > 65535 {
		return nil, fmt.Errorf("invalid SMTP_PORT")
	}
	smtpTLS := strings.ToLower(getEnv("SMTP_TLS", "starttls"))
	switch smtpTLS {
	case "starttls", "ssl", "none":
	default:
		return nil, fmt.Errorf("SMTP_TLS must be starttls, ssl, or none")
	}

	enableSwagger, err := parseBool(getEnv("ENABLE_SWAGGER", strconv.FormatBool(appEnv != "production")))
	if err != nil {
		return nil, fmt.Errorf("invalid ENABLE_SWAGGER: %w", err)
	}

	googleClientID := os.Getenv("GOOGLE_CLIENT_ID")
	googleClientSecret := os.Getenv("GOOGLE_CLIENT_SECRET")
	googleRedirectURL := getEnv("GOOGLE_REDIRECT_URL", "http://localhost:8080/api/v1/auth/google/callback")
	if (googleClientID == "") != (googleClientSecret == "") {
		return nil, fmt.Errorf("GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET must both be set or both be empty")
	}
	if googleClientID != "" {
		if _, err := parseHTTPURL(googleRedirectURL); err != nil {
			return nil, fmt.Errorf("invalid GOOGLE_REDIRECT_URL: %w", err)
		}
	}

	return &Config{
		AppEnv:              appEnv,
		AppPort:             appPort,
		DatabaseURL:         dbURL,
		RedisURL:            redisURL,
		DatasetsDir:         datasetsDir,
		GroqAPIKey:          groqAPIKey,
		GroqBaseURL:         groqBaseURL,
		GroqModel:           groqModel,
		GroqTimeout:         groqTimeout,
		EarlyWarningAIURL:   ewURL,
		EarlyWarningTimeout: ewTimeout,
		JWTSecret:           jwtSecret,
		JWTExpiry:           jwtExpiry,
		JWTIssuer:           getEnv("JWT_ISSUER", "geazy-api"),
		JWTAudience:         getEnv("JWT_AUDIENCE", "geazy-web"),
		RefreshTokenExpiry:  refreshExpiry,
		ResetTokenExpiry:    resetExpiry,
		CORSOrigins:         origins,
		TrustedProxies:      trustedProxies,
		FrontendURL:         frontendURL,
		CookieSecure:        cookieSecure,
		CookieDomain:        strings.TrimSpace(os.Getenv("COOKIE_DOMAIN")),
		CookieSameSite:      cookieSameSite,
		SMTPHost:            strings.TrimSpace(os.Getenv("SMTP_HOST")),
		SMTPPort:            smtpPort,
		SMTPUsername:        os.Getenv("SMTP_USERNAME"),
		SMTPPassword:        os.Getenv("SMTP_PASSWORD"),
		SMTPFrom:            getEnv("SMTP_FROM", "Geazy <no-reply@geazy.local>"),
		SMTPTLS:             smtpTLS,
		GoogleClientID:      googleClientID,
		GoogleClientSecret:  googleClientSecret,
		GoogleRedirectURL:   googleRedirectURL,
		EnableSwagger:       enableSwagger,
	}, nil
}

func splitCSV(raw string) []string {
	var out []string
	for _, item := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(item); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}

func parseBool(raw string) (bool, error) {
	value, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return false, fmt.Errorf("expected true or false")
	}
	return value, nil
}

func parseHTTPURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("must start with http:// or https://")
	}
	if parsed.Host == "" {
		return nil, fmt.Errorf("missing host")
	}
	return parsed, nil
}

func getEnv(key, fallback string) string {
	if val := os.Getenv(key); val != "" {
		return val
	}
	return fallback
}
