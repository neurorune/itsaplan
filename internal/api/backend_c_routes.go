package api

import "net/http"

// registerBackendC wires the integration surface: webhooks, MCP, SCIM,
// Slack/Discord/Telegram accounts, git accounts, project git settings and
// import/export jobs. It is called once from Handler so misc.go does not
// register the same patterns twice.
func (s *Server) registerBackendC(mux *http.ServeMux) {
	// webhooks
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

	// MCP streamable HTTP
	mux.HandleFunc("GET /mcp", s.h(s.mcpV2Get))
	mux.HandleFunc("POST /mcp", s.h(s.mcpV2Post))
	mux.HandleFunc("DELETE /mcp", s.h(s.mcpV2Delete))

	// OAuth / OIDC discovery documents MCP clients read to find the
	// authorization server. They are public by design and carry no secrets.
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.h(s.mcpOAuthMetadata))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server/{rest...}", s.h(s.mcpOAuthMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration", s.h(s.mcpOIDCMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration/{rest...}", s.h(s.mcpOIDCMetadata))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.h(s.mcpProtectedResource))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/{rest...}", s.h(s.mcpProtectedResource))

	// SCIM administration (instance and workspace scopes)
	mux.HandleFunc("GET /god/scim", s.h(s.godScim))
	mux.HandleFunc("PATCH /god/scim", s.h(s.saveGodSetting("scim")))
	mux.HandleFunc("GET /god/scim/groups", s.h(s.scimAdminGroupsHandler))
	mux.HandleFunc("GET /god/scim/projects", s.h(s.scimAdminProjects))
	mux.HandleFunc("POST /god/scim/token", s.h(s.scimAdminToken))
	mux.HandleFunc("PUT /god/scim/groups/{groupId}/mappings", s.h(s.scimAdminMappings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim", s.h(s.workspaceSCIM))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}/scim", s.h(s.saveWorkspaceSCIM))
	mux.HandleFunc("POST /workspaces/{workspaceId}/scim/token", s.h(s.scimAdminToken))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/groups", s.h(s.scimAdminGroupsHandler))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/projects", s.h(s.scimAdminProjects))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/scim/groups/{groupId}/mappings", s.h(s.scimAdminMappings))

	// SCIM 2.0 protocol
	mux.HandleFunc("GET /scim/v2/ServiceProviderConfig", s.h(s.scimV2ServiceProviderConfig))
	mux.HandleFunc("GET /scim/v2/ResourceTypes", s.h(s.scimV2ResourceTypes))
	mux.HandleFunc("GET /scim/v2/ResourceTypes/{id}", s.h(s.scimV2ResourceType))
	mux.HandleFunc("GET /scim/v2/Schemas", s.h(s.scimV2Schemas))
	mux.HandleFunc("GET /scim/v2/Schemas/{id}", s.h(s.scimV2Schema))
	mux.HandleFunc("GET /scim/v2/Users", s.h(s.scimV2ListUsers))
	mux.HandleFunc("POST /scim/v2/Users", s.h(s.scimV2CreateUser))
	mux.HandleFunc("GET /scim/v2/Users/{id}", s.h(s.scimV2GetUser))
	mux.HandleFunc("PUT /scim/v2/Users/{id}", s.h(s.scimV2PutUser))
	mux.HandleFunc("PATCH /scim/v2/Users/{id}", s.h(s.scimV2PatchUser))
	mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.h(s.scimV2DeleteUser))
	mux.HandleFunc("GET /scim/v2/Groups", s.h(s.scimV2ListGroups))
	mux.HandleFunc("POST /scim/v2/Groups", s.h(s.scimV2CreateGroup))
	mux.HandleFunc("GET /scim/v2/Groups/{id}", s.h(s.scimV2GetGroup))
	mux.HandleFunc("PUT /scim/v2/Groups/{id}", s.h(s.scimV2PutGroup))
	mux.HandleFunc("PATCH /scim/v2/Groups/{id}", s.h(s.scimV2PatchGroup))
	mux.HandleFunc("DELETE /scim/v2/Groups/{id}", s.h(s.scimV2DeleteGroup))

	// Slack, Discord, Telegram and Web Push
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
	mux.HandleFunc("GET /push/config", s.h(s.pushConfig))
	mux.HandleFunc("GET /push/subscriptions", s.h(s.pushSubscriptions))
	mux.HandleFunc("POST /push/subscriptions", s.h(s.pushSubscribe))
	mux.HandleFunc("DELETE /push/subscriptions", s.h(s.pushUnsubscribe))

	// git accounts
	mux.HandleFunc("GET /account/git-accounts", s.h(s.gitAccountsV2))
	mux.HandleFunc("POST /account/git-accounts", s.h(s.linkGitAccountV2))
	mux.HandleFunc("POST /account/git-accounts/check", s.h(s.checkGitAccountV2))
	mux.HandleFunc("DELETE /account/git-accounts/{accountId}", s.h(s.unlinkGitAccountV2))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/repositories", s.h(s.gitAccountRepositoriesV2))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/synced-repositories", s.h(s.gitAccountSyncedRepositories))

	// project git + import/export
	mux.HandleFunc("GET /projects/{projectRef}/repositories", s.h(s.projectRepositories))
	mux.HandleFunc("GET /projects/{projectRef}/settings/git", s.h(s.projectGitSettings))
	mux.HandleFunc("PATCH /projects/{projectRef}/settings/git", s.h(s.updateProjectGitSettings))
	mux.HandleFunc("POST /projects/{projectRef}/settings/git/secret", s.h(s.projectGitSecret))
	mux.HandleFunc("GET /projects/{projectRef}/settings/git/connections", s.h(s.projectGitConnections))
	mux.HandleFunc("POST /projects/{projectRef}/settings/git/connections/{connectionId}/repositories", s.h(s.addProjectGitRepository))
	mux.HandleFunc("GET /projects/{projectRef}/settings/git/connections/{connectionId}/repositories", s.h(s.projectRepositories))
	mux.HandleFunc("DELETE /projects/{projectRef}/settings/git/connections/{connectionId}/repositories/{repositoryId}", s.h(s.removeProjectGitRepository))
	mux.HandleFunc("GET /projects/{projectRef}/settings/git/repositories/{repositoryId}/mapping", s.h(s.gitRepositoryMapping))
	mux.HandleFunc("PATCH /projects/{projectRef}/settings/git/repositories/{repositoryId}", s.h(s.updateGitRepositoryMapping))
	mux.HandleFunc("POST /projects/{projectRef}/settings/git/repositories/{repositoryId}/issues/import", s.h(s.importGitIssues))
	mux.HandleFunc("GET /projects/{projectRef}/import-jobs", s.h(s.listImportJobs))
	mux.HandleFunc("POST /projects/{projectRef}/import-jobs", s.h(s.createImportJob))
	mux.HandleFunc("GET /projects/{projectRef}/import-jobs/export", s.h(s.exportImportJob))
	mux.HandleFunc("POST /projects/{projectRef}/import-jobs/{kind}/preview", s.h(s.importPreview))
	mux.HandleFunc("POST /projects/{projectRef}/import-jobs/{kind}/test-connection", s.h(s.importTestConnection))
	mux.HandleFunc("POST /projects/{projectRef}/import-jobs/test-connection", s.h(s.importTestConnection))
	// CSV/JSON issue import drafts. These are NOT import jobs: /imports/{id}
	// addresses a draft created from an uploaded chat attachment.
	mux.HandleFunc("POST /projects/{projectRef}/imports", s.h(s.createIssueImport))
	mux.HandleFunc("GET /imports/{importId}", s.h(s.getIssueImport))
	mux.HandleFunc("POST /imports/{importId}/confirm", s.h(s.confirmIssueImport))
	mux.HandleFunc("POST /imports/{importId}/cancel", s.h(s.cancelIssueImport))
	mux.HandleFunc("GET /import-jobs/{id}", s.h(s.getImportJob))
	mux.HandleFunc("GET /import-jobs/{id}/log", s.h(s.importJobLog))
	mux.HandleFunc("POST /import-jobs/{id}/{action}", s.h(s.importJobAction("")))

	// team git + MCP settings
	mux.HandleFunc("PATCH /teams/{teamId}/mcp", s.h(s.updateTeamMCP))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections", s.h(s.teamGitConnections))
	mux.HandleFunc("POST /teams/{teamId}/settings/git/connections", s.h(s.createTeamGitConnection))
	mux.HandleFunc("DELETE /teams/{teamId}/settings/git/connections/{connectionId}", s.h(s.deleteTeamGitConnection))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections/{connectionId}/repositories", s.h(s.teamGitRepositories))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections/{connectionId}/synced-repositories", s.h(s.teamGitRepositories))

	// instance and workspace integration settings
	mux.HandleFunc("GET /god/slack-settings", s.h(s.godSlackSettings))
	mux.HandleFunc("PUT /god/slack-settings", s.h(s.saveGodSlackSettings))
	mux.HandleFunc("GET /god/discord-settings", s.h(s.godDiscordSettings))
	mux.HandleFunc("PUT /god/discord-settings", s.h(s.saveGodDiscordSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/slack-settings", s.h(s.workspaceSlackSettings))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/slack-settings", s.h(s.saveWorkspaceSlackSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/discord-settings", s.h(s.workspaceDiscordSettings))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/discord-settings", s.h(s.saveWorkspaceDiscordSettings))
}
