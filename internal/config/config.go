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

	// S3-compatible object storage (RustFS, MinIO, AWS S3). When S3Endpoint and
	// S3Bucket are set the blob store uses S3 instead of the local disk.
	S3Endpoint        string
	S3Bucket          string
	S3Region          string
	S3AccessKeyID     string
	S3SecretAccessKey string
	S3SessionToken    string
	S3ForcePathStyle  bool

	EncryptionKey string

	SessionTTL  time.Duration
	AllowSignup bool
	// CookieDomain is the Domain attribute of the session cookie. Empty keeps
	// it host-only; set it when the web app and api are on sibling subdomains.
	CookieDomain string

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
	OIDCScopes       []string
	OIDCUsePKCE      bool

	OpenAIBaseURL string
	OpenAIAPIKey  string
	AgentModel    string

	GitHubToken string
	LogLevel    string

	VAPIDPublicKey  string
	VAPIDPrivateKey string
	WebPushSubject  string

	// SSRF guard allowlist (exact hostnames).
	SSRFAllowedHosts []string

	// Worker tuning.
	WorkerPollInterval       time.Duration
	WorkerConcurrency        int
	WebhookMaxAttempts       int
	WebhookDisableThreshold  int
	WebhookLeaseSeconds      int
	WebhookRetentionDays     int
	NotificationMaxAttempts  int
	NotificationLeaseSeconds int
	ImportPollInterval       time.Duration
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

func getenvFirst(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func splitList(raw string, def []string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return def
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if v := strings.TrimSpace(part); v != "" {
			out = append(out, v)
		}
	}
	if len(out) == 0 {
		return def
	}
	return out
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

		S3Endpoint:        strings.TrimRight(getenv("S3_ENDPOINT", ""), "/"),
		S3Bucket:          getenv("S3_BUCKET", ""),
		S3Region:          getenv("S3_REGION", "us-east-1"),
		S3AccessKeyID:     getenv("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey: getenv("S3_SECRET_ACCESS_KEY", ""),
		S3SessionToken:    getenv("S3_SESSION_TOKEN", ""),
		S3ForcePathStyle:  getbool("S3_FORCE_PATH_STYLE", true),

		EncryptionKey: getenv("APP_ENCRYPTION_KEY", ""),

		SessionTTL:   time.Duration(getint("SESSION_TTL_HOURS", 720)) * time.Hour,
		AllowSignup:  getbool("ALLOW_SIGNUP", true),
		CookieDomain: getenv("COOKIE_DOMAIN", ""),

		SMTPHost:     getenv("SMTP_HOST", ""),
		SMTPPort:     getint("SMTP_PORT", 587),
		SMTPUser:     getenv("SMTP_USER", ""),
		SMTPPassword: getenv("SMTP_PASSWORD", ""),
		SMTPFrom:     getenv("SMTP_FROM", "It's a Plan <no-reply@itsaplan.local>"),
		SMTPTLS:      getbool("SMTP_TLS", true),

		TelegramToken: getenv("TELEGRAM_BOT_TOKEN", ""),

		OIDCIssuer:       strings.TrimRight(getenvFirst("OIDC_ISSUER", "OIDC_DISCOVERY_URL"), "/"),
		OIDCClientID:     getenv("OIDC_CLIENT_ID", ""),
		OIDCClientSecret: getenv("OIDC_CLIENT_SECRET", ""),
		OIDCName:         getenv("OIDC_NAME", "Single sign-on"),
		OIDCScopes:       splitList(getenv("OIDC_SCOPES", ""), []string{"openid", "profile", "email"}),
		OIDCUsePKCE:      getbool("OIDC_PKCE", true),

		OpenAIBaseURL: getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIAPIKey:  getenv("OPENAI_API_KEY", ""),
		AgentModel:    getenv("AGENT_MODEL", "gpt-4o-mini"),

		GitHubToken: getenv("GITHUB_TOKEN", ""),
		LogLevel:    getenv("LOG_LEVEL", "info"),

		VAPIDPublicKey:  getenvFirst("VAPID_PUBLIC_KEY", "WEB_PUSH_VAPID_PUBLIC_KEY"),
		VAPIDPrivateKey: getenvFirst("VAPID_PRIVATE_KEY", "WEB_PUSH_VAPID_PRIVATE_KEY"),
		WebPushSubject:  getenv("WEB_PUSH_SUBJECT", "mailto:admin@localhost"),

		SSRFAllowedHosts: splitList(getenv("SSRF_ALLOWED_HOSTS", ""), nil),

		WorkerPollInterval: time.Duration(getint("WORKER_POLL_MS", 2000)) * time.Millisecond,
		WorkerConcurrency:  getint("WORKER_CONCURRENCY", 4),

		WebhookMaxAttempts:       getint("WEBHOOK_MAX_ATTEMPTS", 8),
		WebhookDisableThreshold:  getint("WEBHOOK_DISABLE_THRESHOLD", 20),
		WebhookLeaseSeconds:      getint("WEBHOOK_LEASE_SECONDS", 120),
		WebhookRetentionDays:     getint("WEBHOOK_CLEANUP_DAYS", 30),
		NotificationMaxAttempts:  getint("NOTIFICATION_MAX_ATTEMPTS", 5),
		NotificationLeaseSeconds: getint("NOTIFICATION_LEASE_SECONDS", 120),
		ImportPollInterval:       time.Duration(getint("IMPORT_POLL_MS", 3000)) * time.Millisecond,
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
	if (c.VAPIDPublicKey == "") != (c.VAPIDPrivateKey == "") {
		return fmt.Errorf("set both VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, or neither")
	}
	if c.S3Endpoint != "" && c.S3Bucket == "" {
		return fmt.Errorf("S3_ENDPOINT requires S3_BUCKET")
	}
	if (c.S3AccessKeyID == "") != (c.S3SecretAccessKey == "") {
		return fmt.Errorf("set both S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY, or neither")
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
