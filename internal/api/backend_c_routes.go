package api

import "net/http"

// registerBackendC wires agents/integrations/enterprise compatibility routes.
// Backend C agent owns this file. Routes registered here must not also be
// registered in registerMisc, otherwise http.ServeMux panics on duplicates.
func (s *Server) registerBackendC(mux *http.ServeMux) {
	// MCP (JSON-RPC over HTTP) plus its OAuth discovery metadata. Auth is
	// enforced per request in mcp.go (API key, bearer token or session).
	s.registerMCP(mux)

	// SCIM 2.0. Every endpoint verifies a SCIM bearer token itself.
	s.registerSCIM(mux)

	// Webhook management and inbound git providers. Signature verification,
	// delivery de-duplication and SSRF validation live in backend_c_webhooks.go.
	mux.HandleFunc("GET /projects/{projectRef}/webhooks", s.h(s.listWebhooksV2))
	mux.HandleFunc("GET /projects/{projectRef}/webhooks/event-types", s.h(s.webhookEventTypesV2))
	mux.HandleFunc("POST /projects/{projectRef}/webhooks", s.h(s.createWebhookV2))
	mux.HandleFunc("GET /webhooks/{webhookId}/deliveries", s.h(s.webhookDeliveriesV2))
	mux.HandleFunc("PATCH /webhooks/{webhookId}", s.h(s.updateWebhookV2))
	mux.HandleFunc("DELETE /webhooks/{webhookId}", s.h(s.deleteWebhookV2))
	mux.HandleFunc("GET /webhooks/{webhookId}/secret", s.h(s.webhookSecretV2))
	mux.HandleFunc("POST /webhooks/{webhookId}/secret", s.h(s.rotateWebhookSecretV2))
	mux.HandleFunc("POST /incoming-webhooks/github/{webhookId}", s.h(s.githubWebhookV2))
	mux.HandleFunc("POST /incoming-webhooks/git/{webhookId}", s.h(s.githubWebhookV2))

	// Git host accounts. Tokens are encrypted at rest and never returned.
	mux.HandleFunc("GET /account/git-accounts", s.h(s.gitAccountsV2))
	mux.HandleFunc("POST /account/git-accounts", s.h(s.linkGitAccountV2))
	mux.HandleFunc("POST /account/git-accounts/check", s.h(s.checkGitAccountV2))
	mux.HandleFunc("DELETE /account/git-accounts/{accountId}", s.h(s.unlinkGitAccountV2))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/repositories", s.h(s.gitAccountRepositoriesV2))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/synced-repositories", s.h(s.gitAccountSyncedRepositories))

	// Slack / Discord / Telegram account linking.
	mux.HandleFunc("GET /slack/accounts", s.h(s.slackAccountsV2))
	mux.HandleFunc("POST /slack/accounts/complete", s.h(s.slackCompleteV2))
	mux.HandleFunc("POST /slack/accounts/{slackTeamId}/link", s.h(s.slackLinkV2))
	mux.HandleFunc("DELETE /slack/accounts/{slackTeamId}", s.h(s.slackUnlinkV2))
	mux.HandleFunc("GET /discord/account", s.h(s.discordAccountV2))
	mux.HandleFunc("POST /discord/account/complete", s.h(s.discordCompleteV2))
	mux.HandleFunc("POST /discord/account/link", s.h(s.discordLinkV2))
	mux.HandleFunc("DELETE /discord/account", s.h(s.discordUnlinkV2))
	mux.HandleFunc("GET /telegram/account", s.h(s.telegramAccountV2))
	mux.HandleFunc("POST /telegram/account/link", s.h(s.telegramLinkV2))
	mux.HandleFunc("DELETE /telegram/account", s.h(s.telegramUnlinkV2))

	// Instance-level integration settings (god admin only).
	mux.HandleFunc("GET /god/slack-settings", s.h(s.godSlackSettings))
	mux.HandleFunc("PUT /god/slack-settings", s.h(s.saveGodSlackSettings))
	mux.HandleFunc("GET /god/discord-settings", s.h(s.godDiscordSettings))
	mux.HandleFunc("PUT /god/discord-settings", s.h(s.saveGodDiscordSettings))

	// Workspace-level integration settings.
	mux.HandleFunc("GET /workspaces/{workspaceId}/slack-settings", s.h(s.workspaceSlackSettings))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/slack-settings", s.h(s.saveWorkspaceSlackSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/discord-settings", s.h(s.workspaceDiscordSettings))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/discord-settings", s.h(s.saveWorkspaceDiscordSettings))
}
