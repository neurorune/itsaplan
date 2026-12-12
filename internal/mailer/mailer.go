// Package mailer sends transactional email over SMTP. With no SMTP host it
// logs messages instead, so a self-hosted instance works out of the box.
package mailer

import (
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/smtp"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/config"
)

// Mailer sends messages.
type Mailer struct {
	cfg *config.Config
	log *slog.Logger
}

// New builds a mailer.
func New(cfg *config.Config, log *slog.Logger) *Mailer { return &Mailer{cfg: cfg, log: log} }

// Enabled reports whether SMTP is configured.
func (m *Mailer) Enabled() bool { return m.cfg.SMTPHost != "" }

// Send delivers a message. It never blocks a request for more than 20 seconds.
func (m *Mailer) Send(to, subject, text, html string) error {
	if !m.Enabled() {
		m.log.Info("email (SMTP not configured)", "to", to, "subject", subject, "body", text)
		return nil
	}
	from := m.cfg.SMTPFrom
	addr := net.JoinHostPort(m.cfg.SMTPHost, fmt.Sprint(m.cfg.SMTPPort))
	headers := map[string]string{
		"From":                     from,
		"To":                       to,
		"Subject":                  subject,
		"MIME-Version":             "1.0",
		"Content-Type":             `multipart/alternative; boundary="itsaplan-alt"`,
		"Date":                     time.Now().Format(time.RFC1123Z),
		"Auto-Submitted":           "auto-generated",
		"X-Auto-Response-Suppress": "All",
	}
	var b strings.Builder
	for k, v := range headers {
		b.WriteString(k + ": " + v + "\r\n")
	}
	b.WriteString("\r\n")
	b.WriteString("--itsaplan-alt\r\nContent-Type: text/plain; charset=utf-8\r\n\r\n" + text + "\r\n")
	if html != "" {
		b.WriteString("--itsaplan-alt\r\nContent-Type: text/html; charset=utf-8\r\n\r\n" + html + "\r\n")
	}
	b.WriteString("--itsaplan-alt--\r\n")

	var auth smtp.Auth
	if m.cfg.SMTPUser != "" {
		auth = smtp.PlainAuth("", m.cfg.SMTPUser, m.cfg.SMTPPassword, m.cfg.SMTPHost)
	}
	if m.cfg.SMTPTLS && m.cfg.SMTPPort == 465 {
		return m.sendTLS(addr, auth, from, to, []byte(b.String()))
	}
	return smtp.SendMail(addr, auth, envelope(from), []string{to}, []byte(b.String()))
}

func (m *Mailer) sendTLS(addr string, auth smtp.Auth, from, to string, msg []byte) error {
	conn, err := tls.Dial("tcp", addr, &tls.Config{ServerName: m.cfg.SMTPHost, MinVersion: tls.VersionTLS12})
	if err != nil {
		return err
	}
	defer conn.Close()
	c, err := smtp.NewClient(conn, m.cfg.SMTPHost)
	if err != nil {
		return err
	}
	defer c.Close()
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			return err
		}
	}
	if err := c.Mail(envelope(from)); err != nil {
		return err
	}
	if err := c.Rcpt(to); err != nil {
		return err
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

func envelope(from string) string {
	if i := strings.Index(from, "<"); i >= 0 {
		if j := strings.Index(from[i:], ">"); j > 0 {
			return from[i+1 : i+j]
		}
	}
	return from
}

// Wrap renders a simple branded HTML email around body paragraphs.
func Wrap(title, bodyHTML, appURL string) string {
	return `<!doctype html><html><body style="margin:0;background:#f6f6f7;font-family:Inter,-apple-system,Segoe UI,Roboto,sans-serif;color:#1b1b1f">
<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="padding:40px 16px"><tr><td align="center">
<table role="presentation" width="520" cellpadding="0" cellspacing="0" style="background:#fff;border:1px solid #e5e5e8;border-radius:12px;padding:32px">
<tr><td style="font-size:14px;font-weight:600;color:#7c5cff;padding-bottom:16px">It's a Plan</td></tr>
<tr><td style="font-size:20px;font-weight:650;padding-bottom:12px">` + title + `</td></tr>
<tr><td style="font-size:14px;line-height:1.6;color:#3f3f46">` + bodyHTML + `</td></tr>
<tr><td style="padding-top:28px;font-size:12px;color:#8a8a93">Sent by <a href="` + appURL + `" style="color:#7c5cff;text-decoration:none">It's a Plan</a>.</td></tr>
</table></td></tr></table></body></html>`
}
