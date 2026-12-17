// Package mailer sends transactional email over SMTP (with TLS/STARTTLS) or
// Resend. With no provider configured it logs messages instead, so a
// self-hosted instance works out of the box.
package mailer

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"os"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
)

// Message is one outbound email.
type Message struct {
	To             string
	Subject        string
	Text           string
	HTML           string
	IdempotencyKey string
}

// Result reports the outcome of one delivery attempt. Retryable is only
// meaningful when OK is false: true for transient network/5xx/429 failures,
// false for permanent rejections such as bad credentials or invalid addresses.
type Result struct {
	OK        bool
	Retryable bool
	Error     string
}

// Mailer sends messages.
type Mailer struct {
	cfg    *config.Config
	log    *slog.Logger
	client *http.Client
}

// New builds a mailer.
func New(cfg *config.Config, log *slog.Logger) *Mailer {
	if log == nil {
		log = slog.Default()
	}
	return &Mailer{cfg: cfg, log: log, client: &http.Client{Timeout: 15 * time.Second}}
}

// Enabled reports whether an outbound email provider is configured.
func (m *Mailer) Enabled() bool {
	if m == nil || m.cfg == nil {
		return false
	}
	return strings.TrimSpace(m.cfg.SMTPHost) != "" || strings.TrimSpace(m.cfg.ResendAPIKey) != ""
}

// Send delivers a message. It never blocks a request for more than the
// configured SMTP timeout (20 seconds by default). With no provider it logs.
func (m *Mailer) Send(to, subject, text, html string) error {
	if !m.Enabled() {
		m.log.Info("email (no provider configured)", "to", to, "subject", subject, "body", text)
		return nil
	}
	res := m.Deliver(Message{To: to, Subject: subject, Text: text, HTML: html})
	if !res.OK {
		m.log.Error("email delivery failed", "to", to, "subject", subject, "error", res.Error)
		return errors.New(res.Error)
	}
	m.log.Info("email delivered", "to", to, "subject", subject)
	return nil
}

// Deliver sends one message and classifies the failure so background workers
// can decide whether to retry.
func (m *Mailer) Deliver(msg Message) Result {
	if !m.Enabled() {
		return Result{OK: false, Retryable: false, Error: "no email provider configured"}
	}
	if strings.TrimSpace(msg.To) == "" {
		return Result{OK: false, Retryable: false, Error: "no recipient"}
	}
	if err := checkHeaderValue(msg.To); err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid recipient"}
	}
	if err := checkHeaderValue(msg.Subject); err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid subject"}
	}
	if _, err := mail.ParseAddress(msg.To); err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid recipient address"}
	}
	if strings.TrimSpace(m.cfg.SMTPHost) != "" {
		return m.sendSMTP(msg)
	}
	return m.sendResend(msg)
}

func checkHeaderValue(v string) error {
	if strings.ContainsAny(v, "\r\n") {
		return errors.New("header contains line break")
	}
	if strings.ContainsRune(v, 0) {
		return errors.New("header contains NUL")
	}
	return nil
}

func (m *Mailer) encryption() string {
	switch strings.ToLower(strings.TrimSpace(m.cfg.SMTPEncryption)) {
	case "", "auto":
		if !m.cfg.SMTPTLS {
			return "none"
		}
		if m.cfg.SMTPPort == 465 {
			return "ssl"
		}
		return "tls"
	case "ssl", "tls", "none":
		return strings.ToLower(strings.TrimSpace(m.cfg.SMTPEncryption))
	}
	// A weird value falls back to the TLS bool rather than silently sending
	// plaintext.
	if m.cfg.SMTPTLS {
		if m.cfg.SMTPPort == 465 {
			return "ssl"
		}
		return "tls"
	}
	return "none"
}

func (m *Mailer) timeout() time.Duration {
	if m.cfg.SMTPTimeout > 0 {
		return m.cfg.SMTPTimeout
	}
	return 20 * time.Second
}

func (m *Mailer) sendSMTP(msg Message) Result {
	from := strings.TrimSpace(m.cfg.SMTPFrom)
	if from == "" {
		from = m.cfg.SMTPUser
	}
	if from == "" {
		return Result{OK: false, Retryable: false, Error: "no From address for SMTP"}
	}
	if err := checkHeaderValue(from); err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid From address"}
	}
	fromAddr, err := mail.ParseAddress(from)
	if err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid From address"}
	}
	toAddr, err := mail.ParseAddress(msg.To)
	if err != nil {
		return Result{OK: false, Retryable: false, Error: "invalid recipient address"}
	}
	addr := net.JoinHostPort(m.cfg.SMTPHost, fmt.Sprint(m.cfg.SMTPPort))
	timeout := m.timeout()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	dialer := &net.Dialer{Timeout: timeout, KeepAlive: 30 * time.Second}
	rawConn, err := dialer.DialContext(ctx, "tcp", addr)
	if err != nil {
		return smtpFailure(err)
	}
	defer rawConn.Close()
	_ = rawConn.SetDeadline(time.Now().Add(timeout))

	tlsConfig := &tls.Config{ServerName: m.cfg.SMTPHost, MinVersion: tls.VersionTLS12}
	enc := m.encryption()
	conn := rawConn
	if enc == "ssl" {
		tlsConn := tls.Client(rawConn, tlsConfig)
		if err := tlsConn.HandshakeContext(ctx); err != nil {
			return smtpFailure(err)
		}
		conn = tlsConn
	}
	c, err := smtp.NewClient(conn, m.cfg.SMTPHost)
	if err != nil {
		return smtpFailure(err)
	}
	defer c.Close()
	if enc == "tls" {
		ok, _ := c.Extension("STARTTLS")
		if !ok {
			return Result{OK: false, Retryable: false, Error: "SMTP server does not support STARTTLS"}
		}
		if err := c.StartTLS(tlsConfig); err != nil {
			return smtpFailure(err)
		}
	}
	if m.cfg.SMTPUser != "" {
		auth := smtp.PlainAuth("", m.cfg.SMTPUser, m.cfg.SMTPPassword, m.cfg.SMTPHost)
		if err := c.Auth(auth); err != nil {
			return smtpFailure(err)
		}
	}
	if err := c.Mail(fromAddr.Address); err != nil {
		return smtpFailure(err)
	}
	if err := c.Rcpt(toAddr.Address); err != nil {
		return smtpFailure(err)
	}
	w, err := c.Data()
	if err != nil {
		return smtpFailure(err)
	}
	body := m.compose(fromAddr.String(), toAddr.Address, msg)
	if _, err := w.Write(body); err != nil {
		_ = w.Close()
		return smtpFailure(err)
	}
	if err := w.Close(); err != nil {
		return smtpFailure(err)
	}
	_ = c.Quit()
	return Result{OK: true}
}

// smtpFailure maps SMTP 5xx replies to non-retryable errors; network errors,
// timeouts and 4xx replies are transient.
func smtpFailure(err error) Result {
	if err == nil {
		return Result{OK: true}
	}
	var tpErr *textproto.Error
	if errors.As(err, &tpErr) && tpErr.Code >= 500 && tpErr.Code < 600 {
		return Result{OK: false, Retryable: false, Error: err.Error()}
	}
	return Result{OK: false, Retryable: true, Error: err.Error()}
}

func (m *Mailer) compose(from, to string, msg Message) []byte {
	subject := mime.QEncoding.Encode("utf-8", strings.TrimSpace(msg.Subject))
	headers := []string{
		"From: " + sanitizeHeaderValue(from),
		"To: " + sanitizeHeaderValue(to),
		"Subject: " + subject,
		"MIME-Version: 1.0",
		"Date: " + time.Now().Format(time.RFC1123Z),
		"Auto-Submitted: auto-generated",
		"X-Auto-Response-Suppress: All",
	}
	boundary := "itsaplan-alt-" + randomToken(12)
	headers = append(headers, `Content-Type: multipart/alternative; boundary="`+boundary+`"`)
	var b bytes.Buffer
	for _, h := range headers {
		b.WriteString(h + "\r\n")
	}
	b.WriteString("\r\n")
	writePart := func(contentType, body string) {
		b.WriteString("--" + boundary + "\r\n")
		b.WriteString("Content-Type: " + contentType + "; charset=utf-8\r\n")
		b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
		// Normalise line endings only, never inject headers because the body
		// is already past the header terminator.
		b.WriteString(strings.ReplaceAll(body, "\r\n", "\n"))
		b.WriteString("\r\n")
	}
	writePart("text/plain", msg.Text)
	if msg.HTML != "" {
		writePart("text/html", msg.HTML)
	}
	b.WriteString("--" + boundary + "--\r\n")
	return b.Bytes()
}

func sanitizeHeaderValue(v string) string {
	return strings.NewReplacer("\r", " ", "\n", " ").Replace(v)
}

func randomToken(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprint(time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

func (m *Mailer) sendResend(msg Message) Result {
	from := strings.TrimSpace(m.cfg.SMTPFrom)
	if from == "" {
		from = strings.TrimSpace(getenvFirst("EMAIL_FROM", "NOTIFICATIONS_EMAIL_FROM"))
	}
	if from == "" {
		return Result{OK: false, Retryable: false, Error: "EMAIL_FROM is required for Resend"}
	}
	body, err := json.Marshal(map[string]any{
		"from":    from,
		"to":      []string{msg.To},
		"subject": msg.Subject,
		"text":    msg.Text,
		"html":    msg.HTML,
	})
	if err != nil {
		return Result{OK: false, Retryable: false, Error: err.Error()}
	}
	req, err := http.NewRequest(http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(body))
	if err != nil {
		return Result{OK: false, Retryable: false, Error: err.Error()}
	}
	req.Header.Set("Authorization", "Bearer "+m.cfg.ResendAPIKey)
	req.Header.Set("Content-Type", "application/json")
	if msg.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", msg.IdempotencyKey)
	}
	client := m.client
	if client == nil {
		client = &http.Client{Timeout: 15 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return Result{OK: false, Retryable: true, Error: err.Error()}
	}
	defer res.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(res.Body, 2048))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return Result{OK: true}
	}
	return Result{OK: false, Retryable: res.StatusCode == 429 || res.StatusCode >= 500,
		Error: fmt.Sprintf("Resend HTTP %d: %s", res.StatusCode, strings.TrimSpace(string(data)))}
}

func getenv(key string) string { return strings.TrimSpace(os.Getenv(key)) }

func getenvFirst(keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
	}
	return ""
}

// Wrap renders a simple branded HTML email around body paragraphs. The title
// is escaped; bodyHTML is trusted markup from the caller.
func Wrap(title, bodyHTML, appURL string) string {
	return `<!doctype html><html><body style="margin:0;background:#f6f6f7;font-family:Inter,-apple-system,Segoe UI,Roboto,sans-serif;color:#1b1b1f">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:40px 16px"><tr><td align="center">
<table role="presentation" width="520" cellpadding="0" cellspacing="0" style="background:#fff;border:1px solid #e5e5e8;border-radius:12px;padding:32px">
<tr><td style="font-size:14px;font-weight:600;color:#7c5cff;padding-bottom:16px">itsplan</td></tr>
<tr><td style="font-size:20px;font-weight:650;padding-bottom:12px">` + EscapeHTML(title) + `</td></tr>
<tr><td style="font-size:14px;line-height:1.6;color:#3f3f46">` + bodyHTML + `</td></tr>
<tr><td style="padding-top:28px;font-size:12px;color:#8a8a93">Sent by <a href="` + EscapeHTML(appURL) + `" style="color:#7c5cff;text-decoration:none">itsplan</a>.</td></tr>
</table></td></tr></table></body></html>`
}

func envelope(from string) string {
	if i := strings.Index(from, "<"); i >= 0 {
		if j := strings.Index(from[i:], ">"); j > 0 {
			return from[i+1 : i+j]
		}
	}
	return from
}
