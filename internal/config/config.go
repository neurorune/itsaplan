// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the complete runtime configuration for every It's a Plan binary.
// The api, worker, bot, web and all-in-one entrypoints share it.
type Config struct {
	AppName string
	Version string

	Mode    string // "all", "api", "worker", "bot", "web"
	Addr    string
	WebAddr string // used by the standalone web binary (reverse-proxies API)
	APIURL  string
	AppURL  string

	DatabaseURL     string
	DatabaseMaxConn int

	StorageDir    string
	MaxUploadSize int64

	EncryptionKey string

	SessionTTL  time.Duration
	AllowSignup bool

	SMTPHost     string
	SMTPPort     int
	SMTPUser     string
	SMTPPassword string
	SMTPFrom     string
	SMTPTLS      bool

	TelegramToken string

	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCName         string

	OpenAIBaseURL string
	OpenAIAPIKey  string
	AgentModel    string

	GitHubToken string
	LogLevel    string

	VAPIDPublicKey  string
	VAPIDPrivateKey string

	// Worker tuning.
	WorkerPollInterval time.Duration
	WorkerConcurrency  int
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getint(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getbool(key string, def bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

// Load reads the environment. It never panics; Validate reports missing
// requirements with an actionable message.
func Load(mode string) (*Config, error) {
	appURL := strings.TrimRight(getenv("APP_URL", "http://localhost:8080"), "/")
	apiURL := strings.TrimRight(getenv("API_URL", appURL), "/")
	c := &Config{
		AppName: getenv("APP_NAME", "It's a Plan"),
		Version: getenv("APP_VERSION", "2.0.0-go"),
		Mode:    mode,
		Addr:    getenv("ADDR", ":"+getenv("PORT", "8080")),
		WebAddr: getenv("WEB_ADDR", ":3001"),
		APIURL:  apiURL,
		AppURL:  appURL,

		DatabaseURL:     getenv("DATABASE_URL", ""),
		DatabaseMaxConn: getint("DATABASE_MAX_CONN", 20),

		StorageDir:    getenv("STORAGE_DIR", "./data/uploads"),
		MaxUploadSize: int64(getint("MAX_UPLOAD_MB", 50)) << 20,

		EncryptionKey: getenv("APP_ENCRYPTION_KEY", ""),

		SessionTTL:  time.Duration(getint("SESSION_TTL_HOURS", 720)) * time.Hour,
		AllowSignup: getbool("ALLOW_SIGNUP", true),

		SMTPHost:     getenv("SMTP_HOST", ""),
		SMTPPort:     getint("SMTP_PORT", 587),
		SMTPUser:     getenv("SMTP_USER", ""),
		SMTPPassword: getenv("SMTP_PASSWORD", ""),
		SMTPFrom:     getenv("SMTP_FROM", "It's a Plan <no-reply@itsaplan.local>"),
		SMTPTLS:      getbool("SMTP_TLS", true),

		TelegramToken: getenv("TELEGRAM_BOT_TOKEN", ""),

		OIDCIssuer:       getenv("OIDC_ISSUER", ""),
		OIDCClientID:     getenv("OIDC_CLIENT_ID", ""),
		OIDCClientSecret: getenv("OIDC_CLIENT_SECRET", ""),
		OIDCName:         getenv("OIDC_NAME", "Single sign-on"),

		OpenAIBaseURL: getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIAPIKey:  getenv("OPENAI_API_KEY", ""),
		AgentModel:    getenv("AGENT_MODEL", "gpt-4o-mini"),

		GitHubToken: getenv("GITHUB_TOKEN", ""),
		LogLevel:    getenv("LOG_LEVEL", "info"),

		VAPIDPublicKey:  getenv("VAPID_PUBLIC_KEY", ""),
		VAPIDPrivateKey: getenv("VAPID_PRIVATE_KEY", ""),

		WorkerPollInterval: time.Duration(getint("WORKER_POLL_MS", 2000)) * time.Millisecond,
		WorkerConcurrency:  getint("WORKER_CONCURRENCY", 4),
	}
	return c, nil
}

// Validate checks the configuration required by the given mode.
func (c *Config) Validate() error {
	if c.DatabaseURL == "" && c.Mode != "web" {
		return fmt.Errorf("DATABASE_URL is required (for example postgres://itsaplan:secret@localhost:5432/itsaplan?sslmode=disable)")
	}
	if len(c.EncryptionKey) != 0 && len(c.EncryptionKey) != 32 && len(c.EncryptionKey) != 44 {
		return fmt.Errorf("APP_ENCRYPTION_KEY must be 32 bytes (raw or base64, 44 chars)")
	}
	switch c.Mode {
	case "all", "api", "worker", "bot", "web", "migrate":
		return nil
	default:
		return fmt.Errorf("unknown mode %q", c.Mode)
	}
}

// IsAllInOne reports whether every component runs in this process.
func (c *Config) IsAllInOne() bool { return c.Mode == "all" }
