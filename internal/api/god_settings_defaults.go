package api

import (
	"regexp"
	"strings"

	"github.com/neurorune/itsaplan/internal/mailer"
)

// godSettingDefaults returns the shape the web app expects from a god
// settings endpoint. Every field the frontend reads unconditionally has to be
// present, or the page crashes when the setting was never saved (the store
// then has no row and would otherwise answer "{}").
func (s *Server) godSettingDefaults(key string) any {
	smtpEnabled := s.Cfg != nil && strings.TrimSpace(s.Cfg.SMTPHost) != ""
	resendEnabled := s.Cfg != nil && strings.TrimSpace(s.Cfg.ResendAPIKey) != ""
	mailConfigured := smtpEnabled || resendEnabled
	var smtpPort, smtpTimeout any
	smtpHost, smtpUser, smtpFrom, smtpEncryption := "", "", "", "none"
	hasSMTPPassword := false
	if s.Cfg != nil {
		if s.Cfg.SMTPPort > 0 {
			smtpPort = s.Cfg.SMTPPort
		}
		if s.Cfg.SMTPTimeout > 0 {
			smtpTimeout = int(s.Cfg.SMTPTimeout.Seconds())
		}
		smtpHost = s.Cfg.SMTPHost
		smtpUser = s.Cfg.SMTPUser
		smtpFrom = s.Cfg.SMTPFrom
		hasSMTPPassword = s.Cfg.SMTPPassword != ""
		switch s.Cfg.SMTPEncryption {
		case "tls", "ssl", "none":
			smtpEncryption = s.Cfg.SMTPEncryption
		}
	}
	switch key {
	case "auth-settings":
		registration := "invite"
		if s.Cfg != nil && s.Cfg.AllowSignup {
			registration = "open"
		}
		return map[string]any{
			"registration": registration, "autoJoin": nil,
			"requireEmailVerification": false, "magicLink": false, "emailPassword": true,
			"trustProviderEmails": true, "personalWorkspaces": true,
			"personalWorkspacesAvailable": true, "inviteTtlDays": 7, "inviteSearch": true,
			"allowedEmailDomains": []string{},
			"signInRateLimit":     5, "emailRateLimit": 3, "magicLinkRateLimit": 3,
			"hasEmailProvider": mailConfigured, "hasSsoProvider": false,
		}
	case "email-settings":
		return map[string]any{
			"smtp": map[string]any{
				"enabled": smtpEnabled, "host": smtpHost, "port": smtpPort,
				"encryption": smtpEncryption, "username": smtpUser,
				"hasPassword": hasSMTPPassword, "timeout": smtpTimeout, "auth": "password",
				"oauth": map[string]any{"tenantId": "", "clientId": "", "hasClientSecret": false},
			},
			"resend":        map[string]any{"enabled": resendEnabled, "hasApiKey": resendEnabled},
			"from":          smtpFrom,
			"allowProjects": true,
		}
	case "email-templates":
		templates := make([]map[string]any, 0, len(mailer.TemplateKeys()))
		for _, k := range mailer.TemplateKeys() {
			tpl, _ := mailer.Template(k)
			group := "notifications"
			switch k {
			case "reset", "verify", "magic", "test":
				group = "auth"
			case "inviteProject", "inviteTeam":
				group = "invite"
			}
			text := map[string]any{"subject": tpl.Subject, "body": tpl.Body, "button": tpl.Button}
			defaults := map[string]any{}
			for _, locale := range mailer.Locales {
				defaults[string(locale)] = text
			}
			templates = append(templates, map[string]any{
				"key": k, "group": group, "variables": emailTemplateVariables(tpl),
				"hasLink":  tpl.Button != "",
				"defaults": defaults,
				"edits":    map[string]any{},
			})
		}
		emptyLayout := map[string]any{"html": "", "css": ""}
		return map[string]any{
			"templates": templates, "layout": emptyLayout, "defaultLayout": emptyLayout,
			"placeholders": []map[string]any{}, "canSend": mailConfigured,
		}
	case "embed-sites":
		return map[string]any{"origins": []string{}}
	case "google-settings":
		return map[string]any{
			"enabled": false, "clientId": "", "hasClientSecret": false, "redirectUri": "",
		}
	case "oidc-settings":
		enabled, label, discovery, clientID, hasSecret, pkce := false, "", "", "", false, false
		scopes := []string{}
		if s.Cfg != nil {
			enabled = s.Cfg.OIDCIssuer != ""
			label = s.Cfg.OIDCName
			discovery = s.Cfg.OIDCIssuer
			clientID = s.Cfg.OIDCClientID
			hasSecret = s.Cfg.OIDCClientSecret != ""
			pkce = s.Cfg.OIDCUsePKCE
			if len(s.Cfg.OIDCScopes) > 0 {
				scopes = s.Cfg.OIDCScopes
			}
		}
		return map[string]any{
			"enabled": enabled, "label": label, "discoveryUrl": discovery,
			"clientId": clientID, "hasClientSecret": hasSecret, "scopes": scopes,
			"pkce": pkce, "redirectUri": "",
		}
	case "slack-settings":
		return map[string]any{
			"enabled": false, "hasBotToken": false, "clientId": "",
			"hasClientSecret": false, "slackTeamName": "", "redirectUrl": "",
		}
	case "discord-settings":
		return map[string]any{
			"enabled": false, "hasBotToken": false, "hasClientSecret": false,
			"applicationName": "", "redirectUrl": "",
		}
	case "telegram-settings":
		hasToken := s.Cfg != nil && s.Cfg.TelegramToken != ""
		return map[string]any{"enabled": hasToken, "botUsername": "", "hasBotToken": hasToken}
	case "hotkey-settings":
		return map[string]any{}
	case "project-defaults":
		return map[string]any{"mcpEnabled": true}
	case "agent-settings":
		return map[string]any{
			"traceRetentionDays": 0, "maxRunSeconds": 1800,
			"maxConcurrentRuns": 0, "maxAnswerChars": 0,
		}
	case "sharing-settings":
		return map[string]any{"enabled": true}
	case "api-docs-settings":
		return map[string]any{"audience": "everyone"}
	case "api-key-settings":
		return map[string]any{"requestsPerMinute": 60, "requestsPerMinuteCap": 0}
	case "storage-settings":
		maxAttachmentMB := 50
		if s.Cfg != nil && s.Cfg.MaxUploadSize > 0 {
			maxAttachmentMB = int(s.Cfg.MaxUploadSize >> 20)
			if maxAttachmentMB < 1 {
				maxAttachmentMB = 1
			}
		}
		return map[string]any{
			"maxAttachmentMb": maxAttachmentMB, "maxAvatarMb": 5,
			"attachmentMimeTypes": []string{}, "projectQuotaMb": 0,
		}
	case "job-settings":
		return map[string]any{
			"webhooks": map[string]any{
				"pollIntervalMs": 5000, "batchSize": 25, "timeoutMs": 10000,
				"maxAttempts": 5, "disableThreshold": 10, "leaseSeconds": 60,
				"retentionDays": 30, "cleanupIntervalMinutes": 60,
			},
			"notifications":    map[string]any{"batchSize": 25, "maxAttempts": 5, "leaseSeconds": 60},
			"imports":          map[string]any{"pollIntervalMs": 10000},
			"agentRuns":        map[string]any{"pollIntervalMs": 3000, "maxAttempts": 3, "leaseSeconds": 120},
			"agentChat":        map[string]any{"leaseSeconds": 120, "maxAttempts": 3, "claimWaitMs": 1000, "claimPollMs": 500, "streamPollMs": 500, "historyMessages": 50},
			"agentInvocations": map[string]any{"pollIntervalMs": 1000, "timeoutMs": 60000},
			"sweeps":           map[string]any{"autoArchiveMinutes": 30, "tracePruneMinutes": 30, "shareExpiryMinutes": 30},
			"bot":              map[string]any{"configPollIntervalMs": 15000},
		}
	}
	return map[string]any{}
}

var emailTemplateVar = regexp.MustCompile(`\{([a-z_]+)\}`)

func emailTemplateVariables(tpl mailer.EmailText) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, m := range emailTemplateVar.FindAllStringSubmatch(tpl.Subject+" "+tpl.Body+" "+tpl.Button, -1) {
		if seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		out = append(out, m[1])
	}
	return out
}

// mergeGodSettingDefaults overlays saved values on defaults, keeping every
// default field the saved object does not carry. Maps merge recursively;
// arrays and scalars from saved win.
func mergeGodSettingDefaults(defaults, saved any) any {
	dm, dok := defaults.(map[string]any)
	sm, sok := saved.(map[string]any)
	if !dok || !sok {
		if saved != nil {
			return saved
		}
		return defaults
	}
	out := make(map[string]any, len(dm)+len(sm))
	for k, v := range dm {
		out[k] = v
	}
	for k, v := range sm {
		if dv, ok := out[k]; ok {
			out[k] = mergeGodSettingDefaults(dv, v)
			continue
		}
		out[k] = v
	}
	return out
}
