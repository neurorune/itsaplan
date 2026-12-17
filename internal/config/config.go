// Package config loads runtime configuration from the environment.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config is the complete runtime configuration for every itsplan binary.
// The api, worker, bot, web and all-in-one entrypoints share it.
type Config struct {
	AppName   string
	Version   string
	BuildName string

	Mode    string // "all", "api", "worker", "bot", "web"
	Addr    string
	WebAddr string // used by the standalone web binary (reverse-proxies API)
	APIURL  string
	AppURL  string
	AppURLs []string

	DatabasePath    string
	DatabaseMaxConn int

	StorageDir    string
	MaxUploadSize int64

	// S3-compatible object storage (RustFS, MinIO, AWS S3). When S3Endpoint and
	// S3Bucket are set the storage backend can use S3 instead of the local disk.
	S3Endpoint         string
	S3Bucket           string
	S3Region           string
	S3AccessKeyID      string
	S3SecretAccessKey  string
	S3SessionToken     string
	S3ForcePathStyle   bool
	S3ExternalEndpoint string

	EncryptionKey string

	SessionTTL     time.Duration
	AllowSignup    bool
	CookieDomain   string
	TrustedProxies []string
	ClientIPHeader string

	SMTPHost       string
	SMTPPort       int
	SMTPUser       string
	SMTPPassword   string
	SMTPFrom       string
	SMTPTLS        bool
	SMTPEncryption string // "none", "tls" (STARTTLS), "ssl" (implicit TLS)
	SMTPTimeout    time.Duration
	ResendAPIKey   string

	TelegramToken         string
	TelegramBaseURL       string
	BotConfigPollInterval time.Duration

	OIDCIssuer       string
	OIDCClientID     string
	OIDCClientSecret string
	OIDCName         string
	OIDCScopes       []string
	OIDCUsePKCE      bool
	OIDCRedirectURL  string

	OpenAIBaseURL string
	OpenAIAPIKey  string
	AgentModel    string

	GitHubToken string
	LogLevel    string

	VAPIDPublicKey  string
	VAPIDPrivateKey string
	WebPushSubject  string

	// SSRF guard: hosts an operator explicitly allows even though they resolve
	// to a private address. Exact hostname matches only.
	SSRFAllowedHosts []string

	// Telemetry is opt-out for upstream parity. The Go port does not send
	// anything today; the flags are kept so deployments remain compatible.
	TelemetryDisabled bool
	DoNotTrack        bool

	// Worker tuning.
	WorkerPollInterval time.Duration
	WorkerConcurrency  int

	WebhookPollInterval     time.Duration
	WebhookBatchSize        int
	WebhookTimeout          time.Duration
	WebhookMaxAttempts      int
	WebhookDisableThreshold int
	WebhookLeaseSeconds     int
	WebhookRetentionDays    int
	WebhookCleanupInterval  time.Duration

	NotificationBatchSize    int
	NotificationMaxAttempts  int
	NotificationLeaseSeconds int

	ImportPollInterval   time.Duration
	SchedulePollInterval time.Duration
	ReminderInterval     time.Duration

	AgentRunPollInterval time.Duration
	AgentRunMaxAttempts  int
	AgentRunLeaseSeconds int
	AgentRunTimeout      time.Duration
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}

func getint(key string, def int) int {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return def
}

func getbool(key string, def bool) bool {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return def
}

func getlist(key string) []string {
	raw := os.Getenv(key)
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if s := strings.TrimSpace(part); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// TrustedOrigins returns the comma-separated APP_URL values without trailing
// slashes. APP_URL may name more than one frontend origin, matching upstream.
func (c *Config) TrustedOrigins() []string {
	var out []string
	for _, raw := range c.AppURLs {
		if s := strings.TrimRight(strings.TrimSpace(raw), "/"); s != "" {
			out = append(out, s)
		}
	}
	if len(out) == 0 {
		for _, part := range strings.Split(c.AppURL, ",") {
			if s := strings.TrimRight(strings.TrimSpace(part), "/"); s != "" {
				out = append(out, s)
			}
		}
	}
	if len(out) == 0 {
		out = []string{"http://localhost:8080"}
	}
	return out
}

// FirstOrigin is the public web origin, used in links and email templates.
func (c *Config) FirstOrigin() string {
	origins := c.TrustedOrigins()
	return origins[0]
}

// Load reads the environment. It never panics; Validate reports missing
// requirements with an actionable message.
func Load(mode string) (*Config, error) {
	appURL := strings.TrimRight(getenv("APP_URL", "http://localhost:8080"), "/")
	apiURL := strings.TrimRight(getenv("API_URL", appURL), "/")

	smtpPort := getint("SMTP_PORT", 587)
	smtpTLS := getbool("SMTP_TLS", true)
	smtpEnc := strings.ToLower(getenv("SMTP_ENCRYPTION", ""))
	if smtpEnc == "" {
		switch {
		case !smtpTLS:
			smtpEnc = "none"
		case smtpPort == 465:
			smtpEnc = "ssl"
		default:
			smtpEnc = "tls"
		}
	}

	pollMS := clamp(getint("WORKER_POLL_MS", 2000), 100, 600000)

	c := &Config{
		AppName:   getenv("APP_NAME", "itsplan"),
		Version:   getenv("APP_VERSION", "2.0.0-go"),
		BuildName: getenv("BUILD_NAME", ""),
		Mode:      mode,
		Addr:      getenv("ADDR", ":"+getenv("PORT", "8080")),
		WebAddr:   getenv("WEB_ADDR", ":3001"),
		APIURL:    apiURL,
		AppURL:    appURL,

		DatabasePath:    getenv("DB_PATH", "./data/itsaplan.db"),
		DatabaseMaxConn: clamp(getint("DATABASE_MAX_CONN", 4), 1, 8),

		StorageDir:    getenv("STORAGE_DIR", "./data/uploads"),
		MaxUploadSize: int64(clamp(getint("MAX_UPLOAD_MB", 50), 1, 4096)) << 20,

		S3Endpoint:         strings.TrimRight(getenv("S3_ENDPOINT", ""), "/"),
		S3Bucket:           getenv("S3_BUCKET", ""),
		S3Region:           getenv("S3_REGION", "us-east-1"),
		S3AccessKeyID:      getenv("S3_ACCESS_KEY_ID", ""),
		S3SecretAccessKey:  getenv("S3_SECRET_ACCESS_KEY", ""),
		S3SessionToken:     getenv("S3_SESSION_TOKEN", ""),
		S3ForcePathStyle:   getbool("S3_FORCE_PATH_STYLE", true),
		S3ExternalEndpoint: strings.TrimRight(getenv("S3_EXTERNAL_ENDPOINT", ""), "/"),

		EncryptionKey: getenv("APP_ENCRYPTION_KEY", ""),

		SessionTTL:     time.Duration(clamp(getint("SESSION_TTL_HOURS", 720), 1, 24*366)) * time.Hour,
		AllowSignup:    getbool("ALLOW_SIGNUP", true),
		CookieDomain:   getenv("COOKIE_DOMAIN", ""),
		TrustedProxies: getlist("TRUSTED_PROXIES"),
		ClientIPHeader: getenv("CLIENT_IP_HEADER", ""),

		SMTPHost:       getenv("SMTP_HOST", ""),
		SMTPPort:       smtpPort,
		SMTPUser:       getenv("SMTP_USER", ""),
		SMTPPassword:   getenv("SMTP_PASSWORD", ""),
		SMTPFrom:       firstNonEmpty(getenv("SMTP_FROM", ""), getenv("EMAIL_FROM", ""), getenv("NOTIFICATIONS_EMAIL_FROM", ""), "itsplan <no-reply@itsaplan.local>"),
		SMTPTLS:        smtpEnc != "none",
		SMTPEncryption: smtpEnc,
		SMTPTimeout:    time.Duration(clamp(getint("SMTP_TIMEOUT_SECONDS", 20), 2, 120)) * time.Second,
		ResendAPIKey:   getenv("RESEND_API_KEY", ""),

		TelegramToken:         getenv("TELEGRAM_BOT_TOKEN", ""),
		TelegramBaseURL:       strings.TrimRight(firstNonEmpty(getenv("TELEGRAM_API_BASE_URL", ""), getenv("TELEGRAM_BASE_URL", "")), "/"),
		BotConfigPollInterval: time.Duration(clamp(getint("BOT_CONFIG_POLL_INTERVAL_MS", 30000), 1000, 3600000)) * time.Millisecond,

		OIDCIssuer:       strings.TrimRight(getenv("OIDC_ISSUER", ""), "/"),
		OIDCClientID:     getenv("OIDC_CLIENT_ID", ""),
		OIDCClientSecret: getenv("OIDC_CLIENT_SECRET", ""),
		OIDCName:         getenv("OIDC_NAME", "Single sign-on"),
		OIDCScopes:       splitDefault(getlist("OIDC_SCOPES"), []string{"openid", "profile", "email"}),
		OIDCUsePKCE:      getbool("OIDC_PKCE", true),
		OIDCRedirectURL:  strings.TrimRight(getenv("OIDC_REDIRECT_URL", ""), "/"),

		OpenAIBaseURL: strings.TrimRight(getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"), "/"),
		OpenAIAPIKey:  getenv("OPENAI_API_KEY", ""),
		AgentModel:    getenv("AGENT_MODEL", "gpt-4o-mini"),

		GitHubToken: getenv("GITHUB_TOKEN", ""),
		LogLevel:    getenv("LOG_LEVEL", "info"),

		VAPIDPublicKey:  firstNonEmpty(getenv("VAPID_PUBLIC_KEY", ""), getenv("WEB_PUSH_VAPID_PUBLIC_KEY", "")),
		VAPIDPrivateKey: firstNonEmpty(getenv("VAPID_PRIVATE_KEY", ""), getenv("WEB_PUSH_VAPID_PRIVATE_KEY", "")),
		WebPushSubject:  getenv("WEB_PUSH_SUBJECT", ""),

		SSRFAllowedHosts: getlist("SSRF_ALLOWED_HOSTS"),

		TelemetryDisabled: getbool("TELEMETRY_DISABLED", false) || optedOut("TELEMETRY_DISABLED"),
		DoNotTrack:        getbool("DO_NOT_TRACK", false) || optedOut("DO_NOT_TRACK"),

		WorkerPollInterval: time.Duration(pollMS) * time.Millisecond,
		WorkerConcurrency:  clamp(getint("WORKER_CONCURRENCY", 4), 1, 32),

		WebhookPollInterval:     time.Duration(clamp(getint("WEBHOOK_POLL_INTERVAL_MS", pollMS), 100, 600000)) * time.Millisecond,
		WebhookBatchSize:        clamp(getint("WEBHOOK_BATCH_SIZE", 20), 1, 500),
		WebhookTimeout:          time.Duration(clamp(getint("WEBHOOK_TIMEOUT_MS", 10000), 1000, 300000)) * time.Millisecond,
		WebhookMaxAttempts:      clamp(getint("WEBHOOK_MAX_ATTEMPTS", 8), 1, 50),
		WebhookDisableThreshold: clamp(getint("WEBHOOK_DISABLE_THRESHOLD", 20), 1, 1000),
		WebhookLeaseSeconds:     clamp(getint("WEBHOOK_LEASE_SECONDS", 120), 10, 3600),
		WebhookRetentionDays:    clamp(getint("WEBHOOK_CLEANUP_DAYS", 30), 1, 3650),
		WebhookCleanupInterval:  time.Duration(clamp(getint("WEBHOOK_CLEANUP_INTERVAL_MINUTES", 10), 1, 1440)) * time.Minute,

		NotificationBatchSize:    clamp(getint("NOTIFICATION_BATCH_SIZE", 20), 1, 500),
		NotificationMaxAttempts:  clamp(getint("NOTIFICATION_MAX_ATTEMPTS", 5), 1, 50),
		NotificationLeaseSeconds: clamp(getint("NOTIFICATION_LEASE_SECONDS", 120), 10, 3600),

		ImportPollInterval:   time.Duration(clamp(getint("IMPORT_POLL_INTERVAL_MS", 3000), 100, 600000)) * time.Millisecond,
		SchedulePollInterval: time.Duration(clamp(getint("SCHEDULE_POLL_INTERVAL_MS", 20000), 500, 3600000)) * time.Millisecond,
		ReminderInterval:     time.Duration(clamp(getint("REMINDER_POLL_INTERVAL_MS", 3600000), 60000, 86400000)) * time.Millisecond,

		AgentRunPollInterval: time.Duration(clamp(getint("AGENT_RUN_POLL_INTERVAL_MS", pollMS), 100, 600000)) * time.Millisecond,
		AgentRunMaxAttempts:  clamp(getint("AGENT_RUN_MAX_ATTEMPTS", 3), 1, 20),
		AgentRunLeaseSeconds: clamp(getint("AGENT_RUN_LEASE_SECONDS", 300), 10, 86400),
		AgentRunTimeout:      time.Duration(clamp(getint("AGENT_RUN_TIMEOUT_MS", 900000), 10000, 3600000)) * time.Millisecond,
	}
	rawAppURL := strings.TrimSpace(os.Getenv("APP_URL"))
	if rawAppURL == "" {
		rawAppURL = "http://localhost:8080"
	}
	c.AppURLs = nil
	for _, part := range strings.Split(rawAppURL, ",") {
		if s := strings.TrimRight(strings.TrimSpace(part), "/"); s != "" {
			c.AppURLs = append(c.AppURLs, s)
		}
	}
	if len(c.AppURLs) == 0 {
		c.AppURLs = []string{"http://localhost:8080"}
	}
	c.AppURL = c.AppURLs[0]
	return c, nil
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func splitDefault(vals, def []string) []string {
	if len(vals) == 0 {
		return def
	}
	return vals
}

func optedOut(key string) bool {
	v := strings.TrimSpace(os.Getenv(key))
	return v != "" && v != "0"
}

// Validate checks the configuration required by the given mode.
func (c *Config) Validate() error {
	if c.DatabasePath == "" && c.Mode != "web" {
		return fmt.Errorf("DB_PATH is required (for example ./data/itsaplan.db)")
	}
	switch c.Mode {
	case "all", "api", "worker", "bot", "web", "migrate":
	default:
		return fmt.Errorf("unknown mode %q", c.Mode)
	}
	if c.SMTPHost != "" {
		if c.SMTPPort < 1 || c.SMTPPort > 65535 {
			return fmt.Errorf("SMTP_PORT must be between 1 and 65535")
		}
		switch c.SMTPEncryption {
		case "none", "tls", "ssl":
		default:
			return fmt.Errorf("SMTP_ENCRYPTION must be one of none, tls, ssl")
		}
	}
	if (c.VAPIDPublicKey == "") != (c.VAPIDPrivateKey == "") {
		return fmt.Errorf("set both VAPID_PUBLIC_KEY and VAPID_PRIVATE_KEY, or neither")
	}
	if c.OIDCIssuer != "" && (c.OIDCClientID == "" || c.OIDCClientSecret == "") {
		return fmt.Errorf("OIDC_ISSUER requires OIDC_CLIENT_ID and OIDC_CLIENT_SECRET")
	}
	if c.S3Endpoint != "" && c.S3Bucket == "" {
		return fmt.Errorf("S3_ENDPOINT requires S3_BUCKET")
	}
	if (c.S3AccessKeyID == "") != (c.S3SecretAccessKey == "") {
		return fmt.Errorf("set both S3_ACCESS_KEY_ID and S3_SECRET_ACCESS_KEY, or neither")
	}
	return nil
}

// IsAllInOne reports whether every component runs in this process.
func (c *Config) IsAllInOne() bool { return c.Mode == "all" }

// WebPushConfigured reports whether complete VAPID settings are present.
func (c *Config) WebPushConfigured() bool {
	return strings.TrimSpace(c.VAPIDPublicKey) != "" &&
		strings.TrimSpace(c.VAPIDPrivateKey) != "" &&
		strings.TrimSpace(c.WebPushSubject) != ""
}
