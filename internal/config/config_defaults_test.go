package config

import (
	"strings"
	"testing"
	"time"
)

// loadEnvVars lists every environment variable Load reads. Tests clear them
// first so results do not depend on the machine running them.
var loadEnvVars = []string{
	"APP_NAME", "APP_VERSION", "ADDR", "PORT", "WEB_ADDR", "API_URL", "APP_URL",
	"DATABASE_URL", "DATABASE_MAX_CONN", "STORAGE_DIR", "MAX_UPLOAD_MB",
	"APP_ENCRYPTION_KEY", "SESSION_TTL_HOURS", "ALLOW_SIGNUP",
	"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASSWORD", "SMTP_FROM", "SMTP_TLS",
	"TELEGRAM_BOT_TOKEN",
	"OIDC_ISSUER", "OIDC_CLIENT_ID", "OIDC_CLIENT_SECRET", "OIDC_NAME",
	"OPENAI_BASE_URL", "OPENAI_API_KEY", "AGENT_MODEL",
	"GITHUB_TOKEN", "LOG_LEVEL",
	"VAPID_PUBLIC_KEY", "VAPID_PRIVATE_KEY",
	"WORKER_POLL_MS", "WORKER_CONCURRENCY",
}

func clearLoadEnv(t *testing.T) {
	t.Helper()
	for _, name := range loadEnvVars {
		t.Setenv(name, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearLoadEnv(t)
	c, err := Load("api")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.AppName != "It's a Plan" {
		t.Errorf("AppName = %q", c.AppName)
	}
	if c.Version != "2.0.0-go" {
		t.Errorf("Version = %q", c.Version)
	}
	if c.Mode != "api" {
		t.Errorf("Mode = %q", c.Mode)
	}
	if c.Addr != ":8080" {
		t.Errorf("Addr = %q, want :8080", c.Addr)
	}
	if c.WebAddr != ":3001" {
		t.Errorf("WebAddr = %q, want :3001", c.WebAddr)
	}
	if c.AppURL != "http://localhost:8080" {
		t.Errorf("AppURL = %q", c.AppURL)
	}
	if c.APIURL != c.AppURL {
		t.Errorf("APIURL = %q, want to fall back to AppURL %q", c.APIURL, c.AppURL)
	}
	if c.DatabaseURL != "" {
		t.Errorf("DatabaseURL = %q, want empty", c.DatabaseURL)
	}
	if c.DatabaseMaxConn != 20 {
		t.Errorf("DatabaseMaxConn = %d, want 20", c.DatabaseMaxConn)
	}
	if c.StorageDir != "./data/uploads" {
		t.Errorf("StorageDir = %q", c.StorageDir)
	}
	if c.MaxUploadSize != 50<<20 {
		t.Errorf("MaxUploadSize = %d, want %d", c.MaxUploadSize, int64(50<<20))
	}
	if c.SessionTTL != 720*time.Hour {
		t.Errorf("SessionTTL = %v, want 720h", c.SessionTTL)
	}
	if !c.AllowSignup {
		t.Error("AllowSignup = false, want true")
	}
	if c.SMTPPort != 587 {
		t.Errorf("SMTPPort = %d, want 587", c.SMTPPort)
	}
	if c.SMTPFrom != "It's a Plan <no-reply@itsaplan.local>" {
		t.Errorf("SMTPFrom = %q", c.SMTPFrom)
	}
	if !c.SMTPTLS {
		t.Error("SMTPTLS = false, want true")
	}
	if c.OIDCName != "Single sign-on" {
		t.Errorf("OIDCName = %q", c.OIDCName)
	}
	if c.OpenAIBaseURL != "https://api.openai.com/v1" {
		t.Errorf("OpenAIBaseURL = %q", c.OpenAIBaseURL)
	}
	if c.AgentModel != "gpt-4o-mini" {
		t.Errorf("AgentModel = %q", c.AgentModel)
	}
	if c.LogLevel != "info" {
		t.Errorf("LogLevel = %q", c.LogLevel)
	}
	if c.WorkerPollInterval != 2*time.Second {
		t.Errorf("WorkerPollInterval = %v, want 2s", c.WorkerPollInterval)
	}
	if c.WorkerConcurrency != 4 {
		t.Errorf("WorkerConcurrency = %d, want 4", c.WorkerConcurrency)
	}
}

func TestLoadReadsEnvironmentOverrides(t *testing.T) {
	clearLoadEnv(t)
	t.Setenv("APP_URL", "https://plan.example.com/")
	t.Setenv("PORT", "9090")
	t.Setenv("DATABASE_URL", "postgres://user:pass@localhost:5432/itsaplan?sslmode=disable")
	t.Setenv("DATABASE_MAX_CONN", "7")
	t.Setenv("MAX_UPLOAD_MB", "5")
	t.Setenv("SESSION_TTL_HOURS", "24")
	t.Setenv("ALLOW_SIGNUP", "false")
	t.Setenv("SMTP_TLS", "false")
	t.Setenv("WORKER_POLL_MS", "500")
	t.Setenv("WORKER_CONCURRENCY", "9")

	c, err := Load("worker")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.AppURL != "https://plan.example.com" {
		t.Errorf("AppURL = %q, want trailing slash trimmed", c.AppURL)
	}
	if c.APIURL != c.AppURL {
		t.Errorf("APIURL = %q, want fallback %q", c.APIURL, c.AppURL)
	}
	if c.Addr != ":9090" {
		t.Errorf("Addr = %q, want :9090", c.Addr)
	}
	if c.DatabaseMaxConn != 7 {
		t.Errorf("DatabaseMaxConn = %d, want 7", c.DatabaseMaxConn)
	}
	if c.MaxUploadSize != 5<<20 {
		t.Errorf("MaxUploadSize = %d, want %d", c.MaxUploadSize, int64(5<<20))
	}
	if c.SessionTTL != 24*time.Hour {
		t.Errorf("SessionTTL = %v, want 24h", c.SessionTTL)
	}
	if c.AllowSignup {
		t.Error("AllowSignup = true, want false")
	}
	if c.SMTPTLS {
		t.Error("SMTPTLS = true, want false")
	}
	if c.WorkerPollInterval != 500*time.Millisecond {
		t.Errorf("WorkerPollInterval = %v, want 500ms", c.WorkerPollInterval)
	}
	if c.WorkerConcurrency != 9 {
		t.Errorf("WorkerConcurrency = %d, want 9", c.WorkerConcurrency)
	}
}

func TestLoadAddrAndAPIURLPrecedence(t *testing.T) {
	clearLoadEnv(t)
	t.Setenv("PORT", "9090")
	t.Setenv("ADDR", "127.0.0.1:7777")
	t.Setenv("APP_URL", "https://app.example.com")
	t.Setenv("API_URL", "https://api.example.com/")

	c, err := Load("api")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.Addr != "127.0.0.1:7777" {
		t.Errorf("Addr = %q, want explicit ADDR to win over PORT", c.Addr)
	}
	if c.APIURL != "https://api.example.com" {
		t.Errorf("APIURL = %q, want explicit API_URL with trailing slash trimmed", c.APIURL)
	}
}

func TestLoadFallsBackOnInvalidValues(t *testing.T) {
	clearLoadEnv(t)
	t.Setenv("DATABASE_MAX_CONN", "not-a-number")
	t.Setenv("MAX_UPLOAD_MB", "12.5")
	t.Setenv("SESSION_TTL_HOURS", "x")
	t.Setenv("ALLOW_SIGNUP", "maybe")
	t.Setenv("SMTP_TLS", "sometimes")

	c, err := Load("api")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if c.DatabaseMaxConn != 20 {
		t.Errorf("DatabaseMaxConn = %d, want default 20", c.DatabaseMaxConn)
	}
	if c.MaxUploadSize != 50<<20 {
		t.Errorf("MaxUploadSize = %d, want default %d", c.MaxUploadSize, int64(50<<20))
	}
	if c.SessionTTL != 720*time.Hour {
		t.Errorf("SessionTTL = %v, want default 720h", c.SessionTTL)
	}
	if !c.AllowSignup {
		t.Error("AllowSignup = false, want default true")
	}
	if !c.SMTPTLS {
		t.Error("SMTPTLS = false, want default true")
	}
}

func TestValidate(t *testing.T) {
	const db = "postgres://localhost/itsaplan"
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"api without database", Config{Mode: "api"}, true},
		{"web without database", Config{Mode: "web"}, false},
		{"api with database", Config{Mode: "api", DatabaseURL: db}, false},
		{"worker with database", Config{Mode: "worker", DatabaseURL: db}, false},
		{"bot with database", Config{Mode: "bot", DatabaseURL: db}, false},
		{"migrate with database", Config{Mode: "migrate", DatabaseURL: db}, false},
		{"all with database", Config{Mode: "all", DatabaseURL: db}, false},
		{"unknown mode", Config{Mode: "banana", DatabaseURL: db}, true},
		{"empty mode", Config{Mode: "", DatabaseURL: db}, true},
		{"short encryption key", Config{Mode: "web", EncryptionKey: strings.Repeat("k", 10)}, true},
		{"32 byte encryption key", Config{Mode: "web", EncryptionKey: strings.Repeat("k", 32)}, false},
		{"44 char encryption key", Config{Mode: "web", EncryptionKey: strings.Repeat("k", 44)}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.cfg.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}

func TestValidateDatabaseErrorIsActionable(t *testing.T) {
	err := (&Config{Mode: "api"}).Validate()
	if err == nil {
		t.Fatal("Validate() = nil, want error")
	}
	if !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("error %q does not mention DATABASE_URL", err)
	}
}

func TestIsAllInOne(t *testing.T) {
	if !(&Config{Mode: "all"}).IsAllInOne() {
		t.Error("mode all should be all-in-one")
	}
	if (&Config{Mode: "api"}).IsAllInOne() {
		t.Error("mode api should not be all-in-one")
	}
}
