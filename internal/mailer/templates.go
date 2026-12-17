package mailer

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Locale identifies an email language, matching the upstream web/email list.
type Locale string

const DefaultLocale Locale = "en"

// Locales is the ordered list supported by the UI and emails.
var Locales = []Locale{
	"en", "uk", "ru", "zh-CN", "zh-TW", "ar", "fa", "fr", "pt-BR",
	"id", "it", "es-ES", "ko", "tr",
}

// IsLocale reports whether value is a supported locale.
func IsLocale(value string) bool {
	for _, l := range Locales {
		if string(l) == value {
			return true
		}
	}
	return false
}

// Direction returns the writing direction for a locale.
func Direction(locale Locale) string {
	if locale == "ar" || locale == "fa" {
		return "rtl"
	}
	return "ltr"
}

// LocaleFromAcceptLanguage mirrors the upstream matcher: honour q-values,
// exact tags, then language prefixes, falling back to English.
func LocaleFromAcceptLanguage(value string) Locale {
	type requested struct {
		tag     string
		quality float64
		index   int
	}
	var reqs []requested
	for i, part := range strings.Split(value, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		bits := strings.Split(part, ";")
		tag := strings.ToLower(strings.TrimSpace(bits[0]))
		q := 1.0
		for _, p := range bits[1:] {
			p = strings.ToLower(strings.TrimSpace(p))
			if strings.HasPrefix(p, "q=") {
				if parsed, err := strconv.ParseFloat(strings.TrimPrefix(p, "q="), 64); err == nil {
					q = parsed
				}
			}
		}
		if tag != "" && q > 0 && q <= 1 {
			reqs = append(reqs, requested{tag: tag, quality: q, index: i})
		}
	}
	// Simple stable sort by quality descending then original order.
	for i := 1; i < len(reqs); i++ {
		for j := i; j > 0; j-- {
			if reqs[j].quality > reqs[j-1].quality ||
				(reqs[j].quality == reqs[j-1].quality && reqs[j].index < reqs[j-1].index) {
				reqs[j], reqs[j-1] = reqs[j-1], reqs[j]
			} else {
				break
			}
		}
	}
	for _, r := range reqs {
		if r.tag == "*" {
			return DefaultLocale
		}
		for _, l := range Locales {
			if strings.ToLower(string(l)) == r.tag {
				return l
			}
		}
		lang := strings.SplitN(r.tag, "-", 2)[0]
		for _, l := range Locales {
			if strings.ToLower(strings.SplitN(string(l), "-", 2)[0]) == lang {
				return l
			}
		}
	}
	return DefaultLocale
}

// EmailText is a template's subject/body/button. Bodies are Markdown-like
// plain text; values are substituted and HTML-escaped at render time.
type EmailText struct {
	Subject string
	Body    string
	Button  string
}

var coreTemplates = map[string]EmailText{
	"reset": {
		Subject: "Reset your password",
		Body:    "Use the link below to set a new password. Ignore this email if you did not ask for it.",
		Button:  "Set a new password",
	},
	"verify": {
		Subject: "Confirm your email address",
		Body:    "Use the link below to confirm this address and finish signing up.",
		Button:  "Confirm the address",
	},
	"magic": {
		Subject: "Your sign-in link",
		Body:    "Use the link below to sign in. It works once and expires shortly.",
		Button:  "Sign in",
	},
	"inviteProject": {
		Subject: "You were invited to {project} on {site_name}",
		Body:    "{inviter} invited you to join {project} as {role}.\n\nOpen the invitation to sign in or create an account. If you did not expect this invitation, you can ignore this email.",
		Button:  "Open the invitation",
	},
	"inviteTeam": {
		Subject: "You were invited to {team} on {site_name}",
		Body:    "{inviter} invited you to join the team {team} as {role}.\n\nOpen the invitation to sign in or create an account. If you did not expect this invitation, you can ignore this email.",
		Button:  "Open the invitation",
	},
	"assigned": {
		Subject: "{ref}: assigned to you",
		Body:    "{actor} assigned this issue to you.\n\n{ref}: {title}",
		Button:  "Open the issue",
	},
	"mentioned": {
		Subject: "{ref}: you were mentioned",
		Body:    "{actor} mentioned you on this issue.\n\n{ref}: {title}",
		Button:  "Open the issue",
	},
	"commented": {
		Subject: "{ref}: new comment",
		Body:    "{actor} commented on this issue.\n\n{ref}: {title}",
		Button:  "Open the comment",
	},
	"stateChanged": {
		Subject: "{ref}: status changed to {to}",
		Body:    "{actor} changed the status of this issue from {from} to {to}.\n\n{ref}: {title}",
		Button:  "Open the issue",
	},
	"reacted": {
		Subject: "{ref}: {actor} reacted to your comment",
		Body:    "{actor} reacted to your comment with {emoji}.\n\n{ref}: {title}",
		Button:  "Open the comment",
	},
	"documentMentioned": {
		Subject: "{document}: you were mentioned",
		Body:    "{actor} mentioned you in this document.\n\n{document}",
		Button:  "Open the document",
	},
	"documentCommentMentioned": {
		Subject: "{document}: you were mentioned",
		Body:    "{actor} mentioned you in a comment on this document.\n\n{document}",
		Button:  "Open the document",
	},
	"test": {
		Subject: "{site_name} email test",
		Body:    "If you can read this, email from {site_name} works.",
		Button:  "",
	},
}

// Template returns a built-in template by key.
func Template(key string) (EmailText, bool) {
	t, ok := coreTemplates[key]
	return t, ok
}

// TemplateKeys lists the built-in template keys.
func TemplateKeys() []string {
	return []string{"reset", "verify", "magic", "inviteProject", "inviteTeam", "assigned",
		"mentioned", "commented", "stateChanged", "reacted", "documentMentioned",
		"documentCommentMentioned", "test"}
}

// EscapeHTML escapes text for interpolation into HTML, including quotes and
// single quotes (matching upstream's escapeHtml).
func EscapeHTML(s string) string {
	return strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	).Replace(s)
}

// RenderTemplate substitutes {name} placeholders in one pass and escapes all
// user-controlled values in the HTML output. Unknown placeholders are left as
// written. The subject is stripped of line breaks.
func RenderTemplate(key string, vars map[string]string, link, appName, appURL string) (subject, text, htmlBody string, err error) {
	tpl, ok := Template(key)
	if !ok {
		return "", "", "", fmt.Errorf("unknown email template %q", key)
	}
	if appName == "" {
		appName = "itsplan"
	}
	value := func(name string) (string, bool) {
		if name == "site_name" {
			return appName, true
		}
		v, ok := vars[name]
		return v, ok
	}
	fill := func(input string, escapeHTML bool) string {
		var b strings.Builder
		for i := 0; i < len(input); {
			if input[i] == '{' {
				if j := strings.IndexByte(input[i+1:], '}'); j >= 0 {
					name := input[i+1 : i+1+j]
					valid := true
					for _, r := range name {
						if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
							valid = false
							break
						}
					}
					if valid {
						if v, ok := value(name); ok {
							if escapeHTML {
								v = EscapeHTML(strings.ReplaceAll(v, "\n", "<br>"))
							}
							b.WriteString(v)
							i += j + 2
							continue
						}
					}
				}
			}
			b.WriteByte(input[i])
			i++
		}
		return b.String()
	}
	subject = strings.NewReplacer("\r", " ", "\n", " ").Replace(fill(tpl.Subject, false))
	plainBody := fill(tpl.Body, false)
	text = plainBody
	if link != "" {
		text += "\n\n" + link
	}
	var htmlBuf strings.Builder
	htmlBuf.WriteString("<p>" + strings.ReplaceAll(fill(tpl.Body, true), "\n", "<br>") + "</p>")
	if link != "" {
		escapedLink := EscapeHTML(link)
		// Only render http(s) links as clickable anchors; anything else is text.
		if u, parseErr := url.Parse(link); parseErr == nil && (u.Scheme == "http" || u.Scheme == "https") {
			button := fill(tpl.Button, true)
			if button != "" {
				htmlBuf.WriteString(`<p><a href="` + escapedLink + `" style="display:inline-block;background:#7c5cff;color:#fff;padding:10px 18px;border-radius:8px;text-decoration:none">` + button + `</a></p>`)
			}
			htmlBuf.WriteString(`<p style="font-size:12px;color:#8a8a93">` + escapedLink + `</p>`)
		} else {
			htmlBuf.WriteString(`<p>` + escapedLink + `</p>`)
		}
	}
	htmlBody = Wrap(subject, htmlBuf.String(), appURL)
	return subject, text, htmlBody, nil
}

// TextToHTML escapes plain text and turns line breaks into <br>, for
// notification payloads without a template.
func TextToHTML(text string) string {
	return "<p>" + strings.ReplaceAll(EscapeHTML(text), "\n", "<br>") + "</p>"
}

// SanitizeSubject removes CR/LF from a subject line.
func SanitizeSubject(subject string) string {
	return strings.TrimSpace(strings.NewReplacer("\r", " ", "\n", " ").Replace(subject))
}
