package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerMisc(mux *http.ServeMux) {
	// notifications
	mux.HandleFunc("GET /notifications", s.h(s.listNotifications))
	mux.HandleFunc("GET /notifications/unread", s.h(s.unreadNotifications))
	mux.HandleFunc("POST /notifications/{id}/read", s.h(s.readNotification))
	mux.HandleFunc("POST /notifications/{id}/snooze", s.h(s.snoozeNotification))
	mux.HandleFunc("POST /notifications/read-all", s.h(s.readAllNotifications))
	mux.HandleFunc("DELETE /notifications/{id}", s.h(s.deleteNotification))
	mux.HandleFunc("DELETE /notifications", s.h(s.clearNotifications))

	// webhooks
	mux.HandleFunc("GET /projects/{projectRef}/webhooks", s.h(s.listWebhooks))
	mux.HandleFunc("GET /projects/{projectRef}/webhooks/event-types", s.h(s.webhookEventTypes))
	mux.HandleFunc("POST /projects/{projectRef}/webhooks", s.h(s.createWebhook))
	mux.HandleFunc("GET /webhooks/{webhookId}/deliveries", s.h(s.webhookDeliveries))
	mux.HandleFunc("PATCH /webhooks/{webhookId}", s.h(s.updateWebhook))
	mux.HandleFunc("DELETE /webhooks/{webhookId}", s.h(s.deleteWebhook))
	mux.HandleFunc("POST /webhooks/{webhookId}/secret", s.h(s.rotateWebhookSecret))
	mux.HandleFunc("POST /incoming-webhooks/github/{webhookId}", s.h(s.githubWebhook))
	mux.HandleFunc("POST /incoming-webhooks/git/{webhookId}", s.h(s.githubWebhook))

	// boards
	mux.HandleFunc("GET /boards", s.h(s.listBoards))
	mux.HandleFunc("POST /boards", s.h(s.createBoard))
	mux.HandleFunc("PATCH /boards/{boardId}", s.h(s.updateBoard))
	mux.HandleFunc("DELETE /boards/{boardId}", s.h(s.deleteBoard))
	mux.HandleFunc("PUT /boards/{boardId}/favorite", s.h(s.favoriteBoard))
	mux.HandleFunc("DELETE /boards/{boardId}/favorite", s.h(s.unfavoriteBoard))

	// views extras
	mux.HandleFunc("PUT /views/{viewId}/favorite", s.h(s.favoriteView))
	mux.HandleFunc("DELETE /views/{viewId}/favorite", s.h(s.unfavoriteView))
	mux.HandleFunc("PUT /views/{viewId}/hidden", s.h(s.hideView))
	mux.HandleFunc("DELETE /views/{viewId}/hidden", s.h(s.unhideView))
	mux.HandleFunc("POST /views/{viewId}/publish", s.h(s.publishView))
	mux.HandleFunc("DELETE /views/{viewId}/share", s.h(s.unshareView))

	// shares
	mux.HandleFunc("GET /projects/{projectRef}/shares", s.h(s.projectShares))
	mux.HandleFunc("DELETE /projects/{projectRef}/shares", s.h(s.clearProjectShares))
	mux.HandleFunc("GET /issues/{issueId}/share/documents", s.h(s.issueShareDocuments))
	mux.HandleFunc("GET /share/issue/{token}", s.h(s.publicIssue))
	mux.HandleFunc("GET /share/issue/{token}/issues/{issueId}", s.h(s.publicIssueSub))
	mux.HandleFunc("GET /share/document/{token}/issues/{issueId}", s.h(s.publicDocumentIssue))
	mux.HandleFunc("GET /share/view/{token}", s.h(s.publicView))
	mux.HandleFunc("GET /share/view/{token}/issues/{issueId}", s.h(s.publicViewIssue))
	mux.HandleFunc("GET /share/view/{token}/calendar.ics", s.h(s.publicViewCalendar))

	// attachments + media
	mux.HandleFunc("GET /attachments/{publicId}/raw", s.h(s.rawAttachment))
	mux.HandleFunc("GET /attachments/view", s.h(s.viewAttachment))
	mux.HandleFunc("PUT /attachments/{publicId}", s.h(s.renameAttachment))
	mux.HandleFunc("GET /initiative-attachments/{publicId}/raw", s.h(s.rawInitiativeAttachment))
	mux.HandleFunc("DELETE /initiative-attachments/{publicId}", s.h(s.deleteInitiativeAttachment))
	mux.HandleFunc("GET /avatars/{id}/raw", s.h(s.avatarRaw))
	mux.HandleFunc("POST /me/avatar", s.h(s.uploadAvatar))
	mux.HandleFunc("DELETE /me/avatar", s.h(s.deleteAvatar))
	mux.HandleFunc("GET /chat-attachments/{publicId}", s.h(s.getChatAttachment))
	mux.HandleFunc("GET /chat-attachments/{publicId}/raw", s.h(s.getChatAttachment))
	mux.HandleFunc("GET /projects/{projectRef}/chat-attachments", s.h(s.getChatAttachment))
	mux.HandleFunc("POST /projects/{projectRef}/chat-attachments", s.h(s.uploadChatAttachment))

	// account
	mux.HandleFunc("GET /account/preferences", s.h(s.accountPreferences))
	mux.HandleFunc("PATCH /account/preferences", s.h(s.updateAccountPreferences))
	mux.HandleFunc("GET /account/notification-preferences", s.h(s.accountNotificationPreferences))
	mux.HandleFunc("PATCH /account/notification-preferences", s.h(s.updateAccountNotificationPreferences))
	mux.HandleFunc("GET /account/connected-apps", s.h(s.connectedApps))
	mux.HandleFunc("DELETE /account/connected-apps/{clientId}", s.h(s.removeConnectedApp))
	mux.HandleFunc("GET /account/git-accounts", s.h(s.gitAccounts))
	mux.HandleFunc("POST /account/git-accounts", s.h(s.linkGitAccount))
	mux.HandleFunc("POST /account/git-accounts/check", s.h(s.checkGitAccount))
	mux.HandleFunc("DELETE /account/git-accounts/{accountId}", s.h(s.unlinkGitAccount))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/repositories", s.h(s.gitAccountRepositories))
	mux.HandleFunc("GET /account/git-accounts/{accountId}/synced-repositories", s.h(s.gitAccountRepositories))
	mux.HandleFunc("GET /me/invites", s.h(s.myInvites))
	mux.HandleFunc("GET /invites/{token}", s.h(s.teamInviteInfo))
	mux.HandleFunc("POST /invites/{token}/accept", s.h(s.acceptTeamInvite))
	mux.HandleFunc("POST /invites/{token}/reject", s.h(s.rejectTeamInvite))

	// settings
	mux.HandleFunc("GET /settings/version", s.h(s.settingsVersion))
	mux.HandleFunc("GET /settings/whats-new", s.h(s.whatsNew))
	mux.HandleFunc("POST /settings/whats-new/seen", s.h(s.seenWhatsNew))
	mux.HandleFunc("GET /settings/hotkeys", s.h(s.hotkeys))
	mux.HandleFunc("GET /settings/storage", s.h(s.storageSettings))
	mux.HandleFunc("GET /settings/api-docs", s.h(s.apiDocsSettings))
	mux.HandleFunc("GET /settings/invite-search", s.h(s.inviteSearch))
	mux.HandleFunc("GET /permission-catalog", s.h(s.permissionCatalog))
	mux.HandleFunc("GET /link-previews", s.h(s.linkPreviews))
	mux.HandleFunc("GET /embed-sites", s.h(s.embedSites))
	mux.HandleFunc("GET /sync/rev", s.h(s.syncRev))

	// platform integrations
	mux.HandleFunc("GET /slack/accounts", s.h(s.slackAccounts))
	mux.HandleFunc("POST /slack/accounts/complete", s.h(s.slackComplete))
	mux.HandleFunc("POST /slack/accounts/{slackTeamId}/link", s.h(s.slackLink))
	mux.HandleFunc("DELETE /slack/accounts/{slackTeamId}", s.h(s.slackUnlink))
	mux.HandleFunc("GET /discord/account", s.h(s.platformAccount))
	mux.HandleFunc("POST /discord/account/complete", s.h(s.platformComplete))
	mux.HandleFunc("POST /discord/account/link", s.h(s.platformComplete))
	mux.HandleFunc("DELETE /discord/account", s.h(s.platformUnlink))
	mux.HandleFunc("GET /telegram/account", s.h(s.platformAccount))
	mux.HandleFunc("POST /telegram/account/link", s.h(s.platformComplete))
	mux.HandleFunc("DELETE /telegram/account", s.h(s.platformUnlink))
	mux.HandleFunc("GET /push/config", s.h(s.pushConfig))
	mux.HandleFunc("GET /push/subscriptions", s.h(s.pushSubscriptions))
	mux.HandleFunc("POST /push/subscriptions", s.h(s.pushSubscribe))
	mux.HandleFunc("DELETE /push/subscriptions", s.h(s.pushUnsubscribe))

	// docs, discovery, mcp
	mux.HandleFunc("GET /", s.h(s.rootCheck))
	mux.HandleFunc("GET /docs", s.h(s.apiDocs))
	mux.HandleFunc("GET /docs/json", s.h(s.openapi))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", s.h(s.oauthMetadata))
	mux.HandleFunc("GET /.well-known/oauth-authorization-server/{rest...}", s.h(s.oauthMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration", s.h(s.openidMetadata))
	mux.HandleFunc("GET /.well-known/openid-configuration/{rest...}", s.h(s.openidMetadata))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource", s.h(s.protectedResource))
	mux.HandleFunc("GET /.well-known/oauth-protected-resource/{rest...}", s.h(s.protectedResource))
	mux.HandleFunc("GET /mcp", s.h(s.mcpGet))
	mux.HandleFunc("POST /mcp", s.h(s.mcpPost))
	mux.HandleFunc("DELETE /mcp", s.h(s.mcpDelete))
	mux.HandleFunc("ALL /api/auth/{rest...}", s.h(s.authCompat))

	// god admin
	mux.HandleFunc("GET /god/users", s.h(s.godUsers))
	mux.HandleFunc("GET /god/users/{userId}", s.h(s.godUser))
	mux.HandleFunc("POST /god/users/{userId}/deactivate", s.h(s.godUserActive(false)))
	mux.HandleFunc("POST /god/users/{userId}/reactivate", s.h(s.godUserActive(true)))
	mux.HandleFunc("POST /god/users/{userId}/verify-email", s.h(s.godVerifyEmail))
	mux.HandleFunc("DELETE /god/users/{userId}", s.h(s.godDeleteUser))
	mux.HandleFunc("GET /god/teams", s.h(s.godTeams))
	mux.HandleFunc("GET /god/teams/{teamId}", s.h(s.godTeam))
	mux.HandleFunc("GET /god/teams/{teamId}/members", s.h(s.godTeamMembers))
	mux.HandleFunc("GET /god/teams/{teamId}/projects", s.h(s.godTeamProjects))
	mux.HandleFunc("GET /god/projects", s.h(s.godProjects))
	mux.HandleFunc("GET /god/projects/{projectId}", s.h(s.godProject))
	mux.HandleFunc("GET /god/roles", s.h(s.godRoles))
	mux.HandleFunc("POST /god/roles", s.h(s.godCreateRole))
	mux.HandleFunc("PATCH /god/roles/{roleId}", s.h(s.godUpdateRole))
	mux.HandleFunc("DELETE /god/roles/{roleId}", s.h(s.godDeleteRole))
	mux.HandleFunc("GET /god/updates", s.h(s.godUpdates))
	mux.HandleFunc("GET /god/updates/releases", s.h(s.godUpdates))
	mux.HandleFunc("POST /god/updates/check", s.h(s.godUpdates))
	mux.HandleFunc("GET /god/scim", s.h(s.godScim))
	mux.HandleFunc("PATCH /god/scim", s.h(s.saveGodSetting("scim")))
	mux.HandleFunc("GET /god/scim/groups", s.h(s.godScimGroups))
	mux.HandleFunc("GET /god/scim/projects", s.h(s.godScimProjects))
	mux.HandleFunc("POST /god/scim/token", s.h(s.godScimToken))
	mux.HandleFunc("PUT /god/scim/groups/{groupId}/mappings", s.h(s.godScimMappings))
	for _, key := range []string{"agent-settings", "api-docs-settings", "api-key-settings", "auth-settings",
		"discord-settings", "email-settings", "email-templates", "embed-sites", "google-settings",
		"hotkey-settings", "job-settings", "oidc-settings", "project-defaults", "sharing-settings",
		"slack-settings", "storage-settings", "telegram-settings"} {
		k := key
		mux.HandleFunc("GET /god/"+k, s.h(s.getGodSetting(k)))
		mux.HandleFunc("PUT /god/"+k, s.h(s.saveGodSetting(k)))
	}
	mux.HandleFunc("POST /god/email-settings/test", s.h(s.godEmailTest))
	mux.HandleFunc("POST /god/email-templates/preview", s.h(s.godEmailPreview))
	mux.HandleFunc("POST /god/email-templates/test", s.h(s.godEmailTest))

	// SCIM 2.0
	mux.HandleFunc("GET /scim/v2/ServiceProviderConfig", s.h(s.scimServiceProviderConfig))
	mux.HandleFunc("GET /scim/v2/ResourceTypes", s.h(s.scimResourceTypes))
	mux.HandleFunc("GET /scim/v2/ResourceTypes/{id}", s.h(s.scimResourceTypes))
	mux.HandleFunc("GET /scim/v2/Schemas", s.h(s.scimSchemas))
	mux.HandleFunc("GET /scim/v2/Schemas/{id}", s.h(s.scimSchemas))
	mux.HandleFunc("GET /scim/v2/Users", s.h(s.scimUsers))
	mux.HandleFunc("POST /scim/v2/Users", s.h(s.scimCreateUser))
	mux.HandleFunc("GET /scim/v2/Users/{id}", s.h(s.scimUser))
	mux.HandleFunc("PUT /scim/v2/Users/{id}", s.h(s.scimUpdateUser))
	mux.HandleFunc("PATCH /scim/v2/Users/{id}", s.h(s.scimUpdateUser))
	mux.HandleFunc("DELETE /scim/v2/Users/{id}", s.h(s.scimDeleteUser))
	mux.HandleFunc("GET /scim/v2/Groups", s.h(s.scimGroups))
	mux.HandleFunc("POST /scim/v2/Groups", s.h(s.scimCreateGroup))
	mux.HandleFunc("GET /scim/v2/Groups/{id}", s.h(s.scimGroup))
	mux.HandleFunc("PUT /scim/v2/Groups/{id}", s.h(s.scimUpdateGroup))
	mux.HandleFunc("PATCH /scim/v2/Groups/{id}", s.h(s.scimUpdateGroup))
	mux.HandleFunc("DELETE /scim/v2/Groups/{id}", s.h(s.scimDeleteGroup))

	// project extras
	mux.HandleFunc("GET /projects/search", s.h(s.searchProjects))
	mux.HandleFunc("GET /projects/work-items", s.h(s.projectWorkItems))
	mux.HandleFunc("GET /projects/{projectRef}/settings", s.h(s.projectSettings))
	mux.HandleFunc("PATCH /projects/{projectRef}/settings", s.h(s.updateProjectSettings))
	mux.HandleFunc("GET /projects/{projectRef}/settings/{section}", s.h(s.projectSettingsSection))
	mux.HandleFunc("PATCH /projects/{projectRef}/settings/{section}", s.h(s.updateProjectSettingsSection))
	mux.HandleFunc("GET /projects/{projectRef}/preferences", s.h(s.projectPreferences))
	mux.HandleFunc("PATCH /projects/{projectRef}/preferences", s.h(s.updateProjectPreferences))
	mux.HandleFunc("GET /projects/{projectRef}/notification-preferences", s.h(s.projectNotificationPreferences))
	mux.HandleFunc("PUT /projects/{projectRef}/notification-preferences", s.h(s.updateProjectNotificationPreferences))
	mux.HandleFunc("GET /projects/{projectRef}/analytics/stats", s.h(s.projectAnalytics))
	mux.HandleFunc("GET /projects/{projectRef}/analytics/{section}", s.h(s.projectAnalytics))
	mux.HandleFunc("GET /projects/{projectRef}/member-candidates", s.h(s.projectMemberCandidates))
	mux.HandleFunc("GET /projects/{projectRef}/members/candidates", s.h(s.projectMemberCandidates))
	mux.HandleFunc("GET /projects/{projectRef}/mention-candidates", s.h(s.projectMentionCandidates))
	mux.HandleFunc("POST /projects/{projectRef}/members", s.h(s.addProjectMember))
	mux.HandleFunc("PATCH /projects/{projectRef}/members/{userId}", s.h(s.updateProjectMember))
	mux.HandleFunc("PATCH /projects/{projectRef}/members/{userId}/description", s.h(s.updateProjectMember))
	mux.HandleFunc("GET /projects/{projectRef}/actions", s.h(s.listIssueActions))
	mux.HandleFunc("GET /projects/{projectRef}/actions/quick", s.h(s.listIssueActions))
	mux.HandleFunc("POST /projects/{projectRef}/actions", s.h(s.createIssueAction))
	mux.HandleFunc("PATCH /projects/{projectRef}/actions/{actionId}", s.h(s.updateIssueAction))
	mux.HandleFunc("DELETE /projects/{projectRef}/actions/{actionId}", s.h(s.deleteIssueAction))
	mux.HandleFunc("PUT /projects/{projectRef}/actions/reorder", s.h(s.reorderIssueActions))
	mux.HandleFunc("GET /projects/{projectRef}/issue-templates", s.h(s.listIssueTemplates))
	mux.HandleFunc("POST /projects/{projectRef}/issue-templates", s.h(s.createIssueTemplate))
	mux.HandleFunc("PATCH /projects/{projectRef}/issue-templates/{templateId}", s.h(s.updateIssueTemplate))
	mux.HandleFunc("DELETE /projects/{projectRef}/issue-templates/{templateId}", s.h(s.deleteIssueTemplate))
	mux.HandleFunc("POST /projects/{projectRef}/copy", s.h(s.copyProject))
	mux.HandleFunc("POST /projects/{projectRef}/charts", s.h(s.projectCharts))
	mux.HandleFunc("GET /projects/{projectRef}/invites", s.h(s.listProjectInvites))
	mux.HandleFunc("POST /projects/{projectRef}/invites", s.h(s.createProjectInvite))
	mux.HandleFunc("POST /projects/{projectRef}/invites/{inviteId}/email", s.h(s.emailProjectInvite))
	mux.HandleFunc("POST /projects/{projectRef}/invites/{inviteId}/renew", s.h(s.renewProjectInvite))
	mux.HandleFunc("DELETE /projects/{projectRef}/invites/{inviteId}", s.h(s.deleteProjectInvite))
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

	// team extras
	mux.HandleFunc("GET /teams/{teamId}/roles", s.h(s.listRoles))
	mux.HandleFunc("GET /teams/{teamId}/roles/options", s.h(s.listRoles))
	mux.HandleFunc("POST /teams/{teamId}/roles", s.h(s.createRole))
	mux.HandleFunc("PATCH /teams/{teamId}/roles/{roleId}", s.h(s.updateRole))
	mux.HandleFunc("DELETE /teams/{teamId}/roles/{roleId}", s.h(s.deleteRole))
	mux.HandleFunc("GET /teams/{teamId}/roles/{roleId}/usage", s.h(s.roleUsage))
	mux.HandleFunc("GET /teams/{teamId}/invites", s.h(s.listTeamInvites))
	mux.HandleFunc("GET /teams/{teamId}/invites/candidates", s.h(s.inviteCandidates))
	mux.HandleFunc("POST /teams/{teamId}/invites/{inviteId}/email", s.h(s.emailTeamInvite))
	mux.HandleFunc("POST /teams/{teamId}/invites/{inviteId}/renew", s.h(s.renewTeamInvite))
	mux.HandleFunc("DELETE /teams/{teamId}/invites/{inviteId}", s.h(s.deleteTeamInvite))
	mux.HandleFunc("GET /teams/{teamId}/project-defaults", s.h(s.teamProjectDefaults))
	mux.HandleFunc("PATCH /teams/{teamId}/project-defaults", s.h(s.updateTeamProjectDefaults))
	mux.HandleFunc("GET /teams/{teamId}/project-templates", s.h(s.teamProjectTemplates))
	mux.HandleFunc("GET /teams/{teamId}/project-templates/{templateId}", s.h(s.teamProjectTemplate))
	mux.HandleFunc("GET /teams/{teamId}/projects/options", s.h(s.teamProjectOptions))
	mux.HandleFunc("GET /teams/{teamId}/projects/{projectId}", s.h(s.teamProject))
	mux.HandleFunc("PATCH /teams/{teamId}/projects/{projectId}", s.h(s.updateTeamProject))
	mux.HandleFunc("DELETE /teams/{teamId}/projects/{projectId}", s.h(s.detachTeamProject))
	mux.HandleFunc("GET /teams/{teamId}/projects/{projectId}/members", s.h(s.teamProjectMembers))
	mux.HandleFunc("POST /teams/{teamId}/projects/{projectId}/archive", s.h(s.archiveTeamProject))
	mux.HandleFunc("POST /teams/{teamId}/projects/{projectId}/restore", s.h(s.restoreTeamProject))
	mux.HandleFunc("POST /teams/{teamId}/projects/{projectId}/copy", s.h(s.copyTeamProject))
	mux.HandleFunc("PATCH /teams/{teamId}/mcp", s.h(s.updateTeamMCP))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections", s.h(s.teamGitConnections))
	mux.HandleFunc("POST /teams/{teamId}/settings/git/connections", s.h(s.createTeamGitConnection))
	mux.HandleFunc("DELETE /teams/{teamId}/settings/git/connections/{connectionId}", s.h(s.deleteTeamGitConnection))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections/{connectionId}/repositories", s.h(s.teamGitRepositories))
	mux.HandleFunc("GET /teams/{teamId}/settings/git/connections/{connectionId}/synced-repositories", s.h(s.teamGitRepositories))

	// workspace extras
	mux.HandleFunc("GET /workspaces/{workspaceId}/managers/candidates", s.h(s.managerCandidates))
	mux.HandleFunc("GET /workspaces/{workspaceId}/project-templates", s.h(s.listProjectTemplates))
	mux.HandleFunc("POST /workspaces/{workspaceId}/project-templates", s.h(s.createProjectTemplate))
	mux.HandleFunc("POST /workspaces/{workspaceId}/project-templates/preview", s.h(s.previewProjectTemplate))
	mux.HandleFunc("POST /workspaces/{workspaceId}/project-templates/import", s.h(s.importProjectTemplate))
	mux.HandleFunc("POST /workspaces/{workspaceId}/project-templates/import/preview", s.h(s.previewProjectTemplate))
	mux.HandleFunc("GET /workspaces/{workspaceId}/project-templates/{templateId}", s.h(s.getProjectTemplate))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}/project-templates/{templateId}", s.h(s.updateProjectTemplate))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/project-templates/{templateId}", s.h(s.deleteProjectTemplate))
	mux.HandleFunc("GET /workspaces/{workspaceId}/project-templates/{templateId}/export", s.h(s.exportProjectTemplate))
	mux.HandleFunc("POST /workspaces/{workspaceId}/project-templates/{templateId}/publication", s.h(s.publishProjectTemplate))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/project-templates/{templateId}/publication", s.h(s.unpublishProjectTemplate))
	mux.HandleFunc("GET /workspaces/{workspaceId}/template-publisher", s.h(s.templatePublisher))
	mux.HandleFunc("POST /workspaces/{workspaceId}/template-publisher", s.h(s.saveTemplatePublisher))
	mux.HandleFunc("GET /workspaces/{workspaceId}/template-publisher/author", s.h(s.templatePublisher))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/template-publisher/author", s.h(s.saveTemplatePublisher))
	mux.HandleFunc("POST /workspaces/{workspaceId}/template-publisher/code", s.h(s.saveTemplatePublisher))
	mux.HandleFunc("GET /workspaces/{workspaceId}/slack-settings", s.h(s.workspaceIntegrationSettings("slack")))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/slack-settings", s.h(s.saveWorkspaceIntegrationSettings("slack")))
	mux.HandleFunc("GET /workspaces/{workspaceId}/discord-settings", s.h(s.workspaceIntegrationSettings("discord")))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/discord-settings", s.h(s.saveWorkspaceIntegrationSettings("discord")))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim", s.h(s.workspaceSCIM))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}/scim", s.h(s.saveWorkspaceSCIM))
	mux.HandleFunc("POST /workspaces/{workspaceId}/scim/token", s.h(s.godScimToken))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/groups", s.h(s.godScimGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/projects", s.h(s.godScimProjects))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/scim/groups/{groupId}/mappings", s.h(s.godScimMappings))

	// issue extras
	mux.HandleFunc("GET /issues/{issueId}/timeline/items", s.h(s.issueTimelineItems))
	mux.HandleFunc("POST /issues/{issueId}/development", s.h(s.linkIssueDevelopment))
	mux.HandleFunc("POST /issues/{issueId}/development/pull-requests", s.h(s.linkIssueDevelopment))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories", s.h(s.issueDevRepositories))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories/{repositoryId}/branches", s.h(s.issueDevBranches))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories/{repositoryId}/pull-requests", s.h(s.issueDevPullRequests))
	mux.HandleFunc("POST /issues/{issueId}/actions/{actionId}", s.h(s.applyIssueAction))
	mux.HandleFunc("GET /imports/{importId}", s.h(s.getImportJob))
	mux.HandleFunc("POST /imports/{importId}/confirm", s.h(s.importJobAction("resume")))
	mux.HandleFunc("POST /imports/{importId}/cancel", s.h(s.importJobAction("cancel")))
	mux.HandleFunc("GET /import-jobs/{id}", s.h(s.getImportJob))
	mux.HandleFunc("POST /import-jobs/{id}/{action}", s.h(s.importJobAction("")))
}

// ---------------- notifications ----------------

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	items, err := s.Store.Notifications(r.Context(), u.ID, queryBool(r, "unread"), queryInt(r, "limit", 50))
	if err != nil {
		return err
	}
	unread, _ := s.Store.UnreadNotificationCount(r.Context(), u.ID)
	return s.ok(w, map[string]any{"notifications": items, "unread": unread})
}

func (s *Server) unreadNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	n, err := s.Store.UnreadNotificationCount(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"count": n})
}

func (s *Server) readNotification(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	read := true
	var in struct {
		Read *bool `json:"read"`
	}
	_ = decodeJSON(r, &in)
	if in.Read != nil {
		read = *in.Read
	}
	if err := s.Store.MarkNotificationRead(r.Context(), id, u.ID, read); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) snoozeNotification(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	var in struct {
		Until   *time.Time `json:"until"`
		Minutes int        `json:"minutes"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	until := time.Now().Add(time.Hour)
	if in.Until != nil {
		until = *in.Until
	} else if in.Minutes > 0 {
		until = time.Now().Add(time.Duration(in.Minutes) * time.Minute)
	}
	if err := s.Store.SnoozeNotification(r.Context(), id, u.ID, until); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "until": until})
}

func (s *Server) readAllNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.MarkAllNotificationsRead(r.Context(), u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteNotification(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "id")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteNotification(r.Context(), id, u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) clearNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.ClearNotifications(r.Context(), u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- webhooks ----------------

func (s *Server) listWebhooks(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	items, err := s.Store.Webhooks(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) webhookEventTypes(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []string{"issue.created", "issue.updated", "issue.deleted", "issue.comment",
		"issue.status_changed", "issue.assigned", "run.completed", "document.created"})
}

func (s *Server) createWebhook(w http.ResponseWriter, r *http.Request) error {
	p, team, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if !s.canManageProject(r, u, p) {
		return forbidden("Only project admins can add webhooks")
	}
	_ = ws
	_ = team
	var in struct {
		URL    string   `json:"url"`
		Events []string `json:"events"`
		Secret string   `json:"secret"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if !strings.HasPrefix(in.URL, "http://") && !strings.HasPrefix(in.URL, "https://") {
		return badRequest("Enter a valid webhook URL")
	}
	secret := in.Secret
	if secret == "" {
		secret = "whsec_" + security.Token(24)
	}
	wb := &store.Webhook{ProjectID: p.ID, URL: in.URL, Secret: secret, Events: in.Events, IsActive: true}
	if wb.Events == nil {
		wb.Events = []string{}
	}
	if err := s.Store.CreateWebhook(r.Context(), wb); err != nil {
		return err
	}
	return s.created(w, map[string]any{"webhook": wb, "secret": secret})
}

func (s *Server) webhookProject(r *http.Request) (*store.Webhook, *store.Project, error) {
	id, err := pathInt(r, "webhookId")
	if err != nil {
		return nil, nil, err
	}
	wb, err := s.Store.WebhookByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Webhook not found")
	}
	p, _, _, err := s.projectByID(r, wb.ProjectID)
	if err != nil {
		return nil, nil, notFound("Webhook not found")
	}
	return wb, p, nil
}

func (s *Server) webhookDeliveries(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProject(r)
	if err != nil {
		return err
	}
	items, err := s.Store.WebhookDeliveries(r.Context(), wb.ID, queryInt(r, "limit", 50))
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) updateWebhook(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProject(r)
	if err != nil {
		return err
	}
	var in struct {
		URL      *string   `json:"url"`
		Events   *[]string `json:"events"`
		IsActive *bool     `json:"isActive"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.URL != nil {
		wb.URL = *in.URL
	}
	if in.Events != nil {
		wb.Events = *in.Events
	}
	if in.IsActive != nil {
		wb.IsActive = *in.IsActive
	}
	if err := s.Store.UpdateWebhook(r.Context(), wb); err != nil {
		return err
	}
	return s.ok(w, wb)
}

func (s *Server) deleteWebhook(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProject(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteWebhook(r.Context(), wb.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) rotateWebhookSecret(w http.ResponseWriter, r *http.Request) error {
	wb, _, err := s.webhookProject(r)
	if err != nil {
		return err
	}
	secret := "whsec_" + security.Token(24)
	wb.Secret = secret
	if err := s.Store.UpdateWebhook(r.Context(), wb); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"secret": secret})
}

func (s *Server) githubWebhook(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "webhookId")
	if err != nil {
		return err
	}
	wb, err := s.Store.WebhookByID(r.Context(), id)
	if err != nil || !wb.IsActive {
		return notFound("Webhook not found")
	}
	return s.ok(w, map[string]any{"ok": true, "received": true})
}

// ---------------- boards ----------------

func (s *Server) listBoards(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	items, err := s.Store.WorkspaceBoards(r.Context(), ws.ID, u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) createBoard(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	var in struct {
		Name       string `json:"name"`
		ProjectIDs []int  `json:"projectIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Board"
	}
	id, err := s.Store.CreateBoard(r.Context(), ws.ID, in.Name, in.ProjectIDs, u.ID)
	if err != nil {
		return err
	}
	b, _ := s.Store.BoardByID(r.Context(), id, u.ID)
	return s.created(w, b)
}

func (s *Server) boardForRequest(r *http.Request) (*store.Board, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, err
	}
	id, err := pathInt(r, "boardId")
	if err != nil {
		return nil, err
	}
	b, err := s.Store.BoardByID(r.Context(), id, u.ID)
	if err != nil {
		return nil, notFound("Board not found")
	}
	ws := s.workspaceOrNil(r)
	if ws != nil && !s.canAccessWorkspace(r, u, ws) {
		return nil, notFound("Board not found")
	}
	return b, nil
}

func (s *Server) workspaceOrNil(r *http.Request) *store.Workspace {
	ws, err := s.workspace(r)
	if err != nil {
		return nil
	}
	return ws
}

func (s *Server) updateBoard(w http.ResponseWriter, r *http.Request) error {
	b, err := s.boardForRequest(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Name       *string        `json:"name"`
		Icon       *string        `json:"icon"`
		Filters    map[string]any `json:"filters"`
		Display    map[string]any `json:"display"`
		IsPrivate  *bool          `json:"isPrivate"`
		ProjectIDs *[]int         `json:"projectIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		b.Name = *in.Name
	}
	if in.Icon != nil {
		b.Icon = in.Icon
	}
	if in.Filters != nil {
		b.Filters = in.Filters
	}
	if in.Display != nil {
		b.Display = in.Display
	}
	if in.IsPrivate != nil {
		b.IsPrivate = *in.IsPrivate
	}
	var pids []int
	if in.ProjectIDs != nil {
		pids = *in.ProjectIDs
	}
	if err := s.Store.UpdateBoard(r.Context(), b, pids); err != nil {
		return err
	}
	full, _ := s.Store.BoardByID(r.Context(), b.ID, u.ID)
	return s.ok(w, full)
}

func (s *Server) deleteBoard(w http.ResponseWriter, r *http.Request) error {
	b, err := s.boardForRequest(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteBoard(r.Context(), b.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) favoriteBoard(w http.ResponseWriter, r *http.Request) error {
	return s.setBoardFavorite(w, r, true)
}

func (s *Server) unfavoriteBoard(w http.ResponseWriter, r *http.Request) error {
	return s.setBoardFavorite(w, r, false)
}

func (s *Server) setBoardFavorite(w http.ResponseWriter, r *http.Request, on bool) error {
	b, err := s.boardForRequest(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	state, err := s.Store.ToggleBoardFavorite(r.Context(), b.ID, u.ID)
	if err != nil {
		return err
	}
	if state != on {
		state, _ = s.Store.ToggleBoardFavorite(r.Context(), b.ID, u.ID)
	}
	return s.ok(w, map[string]any{"favorite": state})
}

// ---------------- view extras ----------------

func (s *Server) viewForRequest(r *http.Request) (*store.View, error) {
	id, err := pathInt(r, "viewId")
	if err != nil {
		return nil, err
	}
	v, err := s.Store.ViewByID(r.Context(), id)
	if err != nil {
		return nil, notFound("View not found")
	}
	if _, _, _, err := s.projectByID(r, v.ProjectID); err != nil {
		return nil, notFound("View not found")
	}
	return v, nil
}

func (s *Server) favoriteView(w http.ResponseWriter, r *http.Request) error {
	return s.setViewPref(w, r, boolPtr(true), nil)
}

func (s *Server) unfavoriteView(w http.ResponseWriter, r *http.Request) error {
	return s.setViewPref(w, r, boolPtr(false), nil)
}

func (s *Server) hideView(w http.ResponseWriter, r *http.Request) error {
	return s.setViewPref(w, r, nil, boolPtr(true))
}

func (s *Server) unhideView(w http.ResponseWriter, r *http.Request) error {
	return s.setViewPref(w, r, nil, boolPtr(false))
}

func boolPtr(v bool) *bool { return &v }

func (s *Server) setViewPref(w http.ResponseWriter, r *http.Request, favorite, hidden *bool) error {
	v, err := s.viewForRequest(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := s.Store.SetViewPreference(r.Context(), v.ID, u.ID, favorite, hidden, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "favorite": favorite, "hidden": hidden})
}

func (s *Server) publishView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.viewForRequest(r)
	if err != nil {
		return err
	}
	token := randomToken(24)
	if err := s.Store.ShareView(r.Context(), v.ID, &token); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": token, "url": "/share/view/" + token})
}

func (s *Server) unshareView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.viewForRequest(r)
	if err != nil {
		return err
	}
	if err := s.Store.ShareView(r.Context(), v.ID, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- shares ----------------

func (s *Server) projectShares(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	shares, err := s.Store.ProjectShares(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, shares)
}

func (s *Server) clearProjectShares(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	if err := s.Store.ClearProjectShares(r.Context(), p.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) issueShareDocuments(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.resolveIssue(r); err != nil {
		return err
	}
	issueID, _ := pathInt(r, "issueId")
	docs, err := s.Store.DocumentsForIssue(r.Context(), issueID)
	if err != nil {
		return err
	}
	return s.ok(w, docs)
}

func (s *Server) publicIssue(w http.ResponseWriter, r *http.Request) error {
	x, err := s.Store.IssueByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Issue not found")
	}
	labels, _ := s.Store.IssueLabels(r.Context(), x.ID)
	comments, _ := s.Store.IssueFeed(r.Context(), x.ID, 200)
	return s.ok(w, map[string]any{"issue": x, "labels": labels, "comments": comments})
}

func (s *Server) publicIssueSub(w http.ResponseWriter, r *http.Request) error {
	x, err := s.Store.IssueByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Issue not found")
	}
	id, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	sub, err := s.Store.IssueByID(r.Context(), id)
	if err != nil || sub.ProjectID != x.ProjectID {
		return notFound("Issue not found")
	}
	return s.ok(w, sub)
}

func (s *Server) publicDocumentIssue(w http.ResponseWriter, r *http.Request) error {
	d, err := s.Store.DocumentByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Document not found")
	}
	id, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	linked, _ := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	for _, x := range linked {
		if x.ID == id {
			return s.ok(w, x)
		}
	}
	return notFound("Issue not found")
}

func (s *Server) publicView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.ViewByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("View not found")
	}
	p, err := s.Store.ProjectByID(r.Context(), v.ProjectID)
	if err != nil {
		return notFound("View not found")
	}
	filter := issueFilterFromQuery(r, p)
	issues, err := s.Store.ListIssues(r.Context(), filter)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"view": v, "project": p, "issues": issues})
}

func (s *Server) publicViewIssue(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.ViewByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("View not found")
	}
	id, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	x, err := s.Store.IssueByID(r.Context(), id)
	if err != nil || x.ProjectID != v.ProjectID {
		return notFound("Issue not found")
	}
	return s.ok(w, x)
}

func (s *Server) publicViewCalendar(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.ViewByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("View not found")
	}
	p, err := s.Store.ProjectByID(r.Context(), v.ProjectID)
	if err != nil {
		return notFound("View not found")
	}
	issues, _ := s.Store.ListIssues(r.Context(), issueFilterFromQuery(r, p))
	if issues == nil {
		issues = []store.IssueWithMeta{}
	}
	var b strings.Builder
	b.WriteString("BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:-//Itsaplan//Calendar//EN\r\n")
	for _, x := range issues {
		if x.DueDate == nil {
			continue
		}
		b.WriteString("BEGIN:VEVENT\r\nUID:" + x.Key + "@itsaplan\r\n")
		b.WriteString("SUMMARY:" + strings.ReplaceAll(x.Title, "\n", " ") + "\r\n")
		b.WriteString("DTSTART;VALUE=DATE:" + x.DueDate.Format("20060102") + "\r\n")
		b.WriteString("END:VEVENT\r\n")
	}
	b.WriteString("END:VCALENDAR\r\n")
	w.Header().Set("Content-Type", "text/calendar; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
	return nil
}

// ---------------- media ----------------

func (s *Server) rawAttachment(w http.ResponseWriter, r *http.Request) error {
	a, key, err := s.Store.AttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, false)
}

func (s *Server) viewAttachment(w http.ResponseWriter, r *http.Request) error {
	a, key, err := s.Store.AttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		a, key, err = s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
	}
	if err != nil {
		return notFound("Attachment not found")
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, true)
}

func (s *Server) renameAttachment(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) rawInitiativeAttachment(w http.ResponseWriter, r *http.Request) error {
	a, key, err := s.Store.InitiativeAttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, true)
}

func (s *Server) deleteInitiativeAttachment(w http.ResponseWriter, r *http.Request) error {
	key, err := s.Store.DeleteInitiativeAttachment(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	_ = s.Storage.Delete(key)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) avatarRaw(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	u, err := s.Store.UserByID(r.Context(), id)
	if err != nil || u.Image == nil || *u.Image == "" {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return nil
	}
	img := *u.Image
	if strings.HasPrefix(img, "data:") || strings.HasPrefix(img, "http") {
		http.Redirect(w, r, img, http.StatusFound)
		return nil
	}
	f, ct, err := s.Storage.Open(img)
	if err != nil {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return nil
	}
	defer f.Close()
	w.Header().Set("Content-Type", ct)
	http.ServeContent(w, r, "avatar", time.Now(), f)
	return nil
}

func (s *Server) uploadAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := r.ParseMultipartForm(maxAttachment); err != nil {
		return badRequest("Choose an image up to 25 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("Choose an image")
	}
	defer file.Close()
	key, _, err := s.Storage.Save(file, header.Filename)
	if err != nil {
		return err
	}
	u.Image = &key
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"image": key, "url": "/avatars/" + u.ID + "/raw"})
}

func (s *Server) deleteAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	u.Image = nil
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) getChatAttachment(w http.ResponseWriter, r *http.Request) error {
	a, key, err := s.Store.ChatAttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, true)
}

func (s *Server) uploadChatAttachment(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := r.ParseMultipartForm(maxAttachment); err != nil {
		return badRequest("Upload a file up to 25 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("Choose a file")
	}
	defer file.Close()
	key, size, err := s.Storage.Save(file, header.Filename)
	if err != nil {
		return err
	}
	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = guessContentType(header.Filename)
	}
	a, err := s.Store.CreateChatAttachment(r.Context(), p.ID, u.ID, key, header.Filename, ct, size)
	if err != nil {
		return err
	}
	a2 := map[string]any{"id": a.ID, "publicId": a.PublicID, "filename": a.Filename,
		"contentType": a.ContentType, "sizeBytes": a.SizeBytes, "url": "/chat-attachments/" + a.PublicID}
	return s.created(w, a2)
}

// ---------------- account ----------------

func (s *Server) accountPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	return s.ok(w, prefs)
}

func (s *Server) updateAccountPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateUserPreferences(r.Context(), u.ID, in); err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	return s.ok(w, prefs)
}

func (s *Server) accountNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	out, _ := prefs["notifications"].(map[string]any)
	if out == nil {
		out = map[string]any{"inApp": true, "email": true, "mentions": true, "assignments": true}
	}
	return s.ok(w, out)
}

func (s *Server) updateAccountNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateUserPreferences(r.Context(), u.ID, map[string]any{"notifications": in}); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) connectedApps(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) removeConnectedApp(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) gitAccounts(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	items, err := s.Store.GitAccounts(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) linkGitAccount(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Provider string `json:"provider"`
		Username string `json:"username"`
		Token    string `json:"token"`
		Code     string `json:"code"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Token == "" && in.Code == "" {
		return badRequest("Provide a personal access token")
	}
	token := firstNonEmpty(in.Token, in.Code)
	if err := s.Store.SetGitAccount(r.Context(), u.ID, firstNonEmpty(in.Provider, "github"), firstNonEmpty(in.Username, u.Name), token); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "provider": firstNonEmpty(in.Provider, "github")})
}

func (s *Server) checkGitAccount(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) unlinkGitAccount(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteGitAccount(r.Context(), u.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) gitAccountRepositories(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) myInvites(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	items, err := s.Store.InvitesForEmail(r.Context(), u.Email)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) teamInviteInfo(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.InviteByToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Invite not found")
	}
	return s.ok(w, v)
}

func (s *Server) acceptTeamInvite(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	v, err := s.Store.InviteByToken(r.Context(), r.PathValue("token"))
	if err != nil || v.Status != "pending" {
		return notFound("Invite not found")
	}
	if !strings.EqualFold(v.Email, u.Email) {
		return forbidden("This invite was sent to a different email")
	}
	if _, err := s.Store.RespondInvite(r.Context(), v.ID, u.ID, "accepted"); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "teamId": v.TeamID, "projectId": v.ProjectID})
}

func (s *Server) rejectTeamInvite(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	v, err := s.Store.InviteByToken(r.Context(), r.PathValue("token"))
	if err != nil || v.Status != "pending" {
		return notFound("Invite not found")
	}
	if _, err := s.Store.RespondInvite(r.Context(), v.ID, u.ID, "rejected"); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- settings + discovery ----------------

func (s *Server) settingsVersion(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"version": s.Cfg.Version, "name": s.Cfg.AppName, "go": true})
}

func (s *Server) whatsNew(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) seenWhatsNew(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) hotkeys(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, defaultHotkeys)
}

var defaultHotkeys = []map[string]any{
	{"keys": []string{"c"}, "action": "Create issue"},
	{"keys": []string{"g", "b"}, "action": "Go to board"},
	{"keys": []string{"g", "i"}, "action": "Go to inbox"},
	{"keys": []string{"/"}, "action": "Search"},
	{"keys": []string{"?"}, "action": "Keyboard shortcuts"},
}

func (s *Server) storageSettings(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"backend": "local", "maxUploadBytes": s.Cfg.MaxUploadSize,
		"canManage": u.Role == "admin", "root": s.Cfg.StorageDir})
}

func (s *Server) apiDocsSettings(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"enabled": true, "url": "/docs"})
}

func (s *Server) inviteSearch(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		return s.ok(w, []any{})
	}
	users, _ := s.Store.ListUsers(r.Context())
	out := []map[string]any{}
	for _, u := range users {
		if strings.Contains(strings.ToLower(u.Name), strings.ToLower(q)) || strings.Contains(strings.ToLower(u.Email), strings.ToLower(q)) {
			out = append(out, map[string]any{"id": u.ID, "name": u.Name, "email": u.Email, "image": u.Image})
			if len(out) >= 10 {
				break
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) permissionCatalog(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []map[string]any{
		{"key": "project.read", "label": "View project"},
		{"key": "project.write", "label": "Edit issues and documents"},
		{"key": "project.manage", "label": "Manage project settings"},
		{"key": "team.manage", "label": "Manage team"},
		{"key": "workspace.manage", "label": "Manage workspace"},
		{"key": "billing.manage", "label": "Manage billing"},
	})
}

func (s *Server) linkPreviews(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) embedSites(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.Setting(r.Context(), "embed-sites")
	if err != nil || v == nil {
		return s.ok(w, []any{})
	}
	var out any
	_ = json.Unmarshal(v, &out)
	return s.ok(w, out)
}

func (s *Server) syncRev(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"rev": time.Now().Unix(), "serverTime": time.Now().UTC()})
}

// ---------------- platform integration stubs ----------------

func (s *Server) slackAccounts(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

func (s *Server) slackComplete(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) slackLink(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) slackUnlink(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) platformAccount(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if strings.Contains(r.URL.Path, "telegram") {
		acct, err := s.Store.TelegramAccountFor(r.Context(), u.ID)
		if err != nil {
			return s.ok(w, map[string]any{"provider": "telegram", "connected": false})
		}
		return s.ok(w, map[string]any{"provider": "telegram", "connected": true, "account": acct})
	}
	return s.ok(w, map[string]any{"provider": "discord", "connected": false})
}

func (s *Server) platformComplete(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if strings.Contains(r.URL.Path, "telegram") {
		code, expires, err := s.Store.CreateTelegramLink(r.Context(), u.ID)
		if err != nil {
			return err
		}
		return s.ok(w, map[string]any{"provider": "telegram", "code": code, "expiresAt": expires,
			"instructions": "Open Telegram and send /start " + code + " to the bot."})
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) platformUnlink(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if strings.Contains(r.URL.Path, "telegram") {
		if err := s.Store.UnlinkTelegram(r.Context(), u.ID); err != nil {
			return err
		}
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) pushConfig(w http.ResponseWriter, r *http.Request) error {
	key, _ := s.Store.Setting(r.Context(), "vapid-public-key")
	var pub string
	if key != nil {
		_ = json.Unmarshal(key, &pub)
	}
	return s.ok(w, map[string]any{"enabled": pub != "", "publicKey": pub})
}

func (s *Server) pushSubscriptions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	subs, _ := prefs["pushSubscriptions"].([]any)
	if subs == nil {
		subs = []any{}
	}
	return s.ok(w, subs)
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	prefs, _ := s.Store.UserPreference(r.Context(), u.ID)
	subs, _ := prefs["pushSubscriptions"].([]any)
	subs = append(subs, in)
	if err := s.Store.UpdateUserPreferences(r.Context(), u.ID, map[string]any{"pushSubscriptions": subs}); err != nil {
		return err
	}
	return s.created(w, map[string]any{"ok": true})
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.Store.UpdateUserPreferences(r.Context(), u.ID, map[string]any{"pushSubscriptions": []any{}}); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- docs + discovery ----------------

func (s *Server) rootCheck(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true, "name": s.Cfg.AppName, "version": s.Cfg.Version})
}

func (s *Server) apiDocs(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(apiDocsHTML))
	return nil
}

const apiDocsHTML = `<!doctype html><html><head><meta charset="utf-8"><title>Itsaplan API</title>
<style>body{font:15px/1.6 system-ui,sans-serif;max-width:900px;margin:40px auto;padding:0 20px;background:#0b0b0d;color:#e7e7ea}
h1{font-size:26px}code{background:#1b1b20;padding:2px 6px;border-radius:5px}a{color:#a78bfa}</style></head>
<body><h1>Itsaplan API</h1><p>The OpenAPI description is available at <a href="/docs/json"><code>/docs/json</code></a>.</p>
<p>Authenticate with <code>x-api-key</code>, <code>Authorization: Bearer</code>, or a session cookie.</p></body></html>`

func (s *Server) openapi(w http.ResponseWriter, r *http.Request) error {
	doc := map[string]any{
		"openapi": "3.1.0",
		"info":    map[string]any{"title": s.Cfg.AppName + " API", "version": s.Cfg.Version},
		"servers": []map[string]any{{"url": s.Cfg.AppURL}},
		"components": map[string]any{"securitySchemes": map[string]any{
			"apiKey": map[string]any{"type": "apiKey", "in": "header", "name": "x-api-key"},
			"bearer": map[string]any{"type": "http", "scheme": "bearer"},
		}},
		"security": []map[string]any{{"apiKey": []any{}}, {"bearer": []any{}}},
		"paths": map[string]any{
			"/auth/login": map[string]any{"post": map[string]any{"summary": "Sign in"}},
			"/projects":   map[string]any{"get": map[string]any{"summary": "List projects"}},
			"/projects/{projectRef}/issues": map[string]any{
				"get":  map[string]any{"summary": "List issues"},
				"post": map[string]any{"summary": "Create issue"},
			},
			"/issues/{issueId}": map[string]any{
				"get":    map[string]any{"summary": "Get issue"},
				"patch":  map[string]any{"summary": "Update issue"},
				"delete": map[string]any{"summary": "Delete issue"},
			},
			"/agent-runs/claim": map[string]any{"post": map[string]any{"summary": "Claim an agent run"}},
			"/mcp":              map[string]any{"post": map[string]any{"summary": "MCP JSON-RPC"}},
		},
	}
	return s.ok(w, doc)
}

func (s *Server) oauthMetadata(w http.ResponseWriter, r *http.Request) error {
	base := strings.TrimRight(s.Cfg.AppURL, "/")
	return s.ok(w, map[string]any{
		"issuer":                           base,
		"authorization_endpoint":           base + "/login",
		"token_endpoint":                   base + "/auth/token",
		"response_types_supported":         []string{"code"},
		"grant_types_supported":            []string{"authorization_code", "refresh_token"},
		"code_challenge_methods_supported": []string{"S256"},
		"scopes_supported":                 []string{"openid", "profile", "email", "offline_access"},
	})
}

func (s *Server) openidMetadata(w http.ResponseWriter, r *http.Request) error {
	base := strings.TrimRight(s.Cfg.AppURL, "/")
	return s.ok(w, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/login",
		"token_endpoint":                        base + "/auth/token",
		"userinfo_endpoint":                     base + "/me",
		"jwks_uri":                              base + "/.well-known/jwks.json",
		"response_types_supported":              []string{"code"},
		"subject_types_supported":               []string{"public"},
		"id_token_signing_alg_values_supported": []string{"RS256"},
		"scopes_supported":                      []string{"openid", "profile", "email"},
	})
}

func (s *Server) protectedResource(w http.ResponseWriter, r *http.Request) error {
	base := strings.TrimRight(s.Cfg.AppURL, "/")
	return s.ok(w, map[string]any{"resource": base, "authorization_servers": []string{base},
		"bearer_methods_supported": []string{"header"}})
}

func (s *Server) authCompat(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) mcpGet(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = fmt.Fprintf(w, "event: endpoint\ndata: %s/mcp\n\n", strings.TrimRight(s.Cfg.AppURL, "/"))
	return nil
}

func (s *Server) mcpDelete(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) mcpPost(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		JSONRPC string          `json:"jsonrpc"`
		ID      any             `json:"id"`
		Method  string          `json:"method"`
		Params  json.RawMessage `json:"params"`
	}
	if err := decodeJSON(r, &req); err != nil {
		return err
	}
	reply := func(result any) error {
		return s.ok(w, map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
	}
	switch req.Method {
	case "initialize":
		return reply(map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "itsaplan", "version": s.Cfg.Version},
		})
	case "tools/list":
		return reply(map[string]any{"tools": []map[string]any{
			{"name": "list_issues", "description": "List issues in a project", "inputSchema": map[string]any{"type": "object"}},
			{"name": "create_issue", "description": "Create an issue", "inputSchema": map[string]any{"type": "object"}},
			{"name": "search", "description": "Search workspace content", "inputSchema": map[string]any{"type": "object"}},
		}})
	case "ping":
		return reply(map[string]any{})
	case "notifications/initialized":
		w.WriteHeader(http.StatusAccepted)
		return nil
	default:
		return s.ok(w, map[string]any{"jsonrpc": "2.0", "id": req.ID,
			"error": map[string]any{"code": -32601, "message": "Method not found"}})
	}
}

// god settings are stored as JSON app settings, editable by instance admins.
func (s *Server) requireAdmin(w http.ResponseWriter, r *http.Request) (*store.User, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, err
	}
	if u.Role != "admin" && u.Role != "owner" {
		return nil, forbidden("Instance admin only")
	}
	return u, nil
}

func (s *Server) getGodSetting(key string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := s.requireAdmin(w, r); err != nil {
			return err
		}
		raw, err := s.Store.Setting(r.Context(), "god:"+key)
		if err != nil || raw == nil {
			return s.ok(w, map[string]any{})
		}
		var out any
		_ = json.Unmarshal(raw, &out)
		return s.ok(w, out)
	}
}

func (s *Server) saveGodSetting(key string) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := s.requireAdmin(w, r); err != nil {
			return err
		}
		var in any
		if err := decodeJSON(r, &in); err != nil {
			return err
		}
		if err := s.Store.SetSetting(r.Context(), "god:"+key, in); err != nil {
			return err
		}
		return s.ok(w, in)
	}
}

func (s *Server) godUsers(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	return s.ok(w, users)
}

func (s *Server) godUser(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	u, err := s.Store.UserByID(r.Context(), r.PathValue("userId"))
	if err != nil {
		return notFound("User not found")
	}
	return s.ok(w, u)
}

func (s *Server) godUserActive(active bool) handlerFunc {
	return func(w http.ResponseWriter, r *http.Request) error {
		if _, err := s.requireAdmin(w, r); err != nil {
			return err
		}
		u, err := s.Store.UserByID(r.Context(), r.PathValue("userId"))
		if err != nil {
			return notFound("User not found")
		}
		u.Active = active
		if err := s.Store.UpdateUser(r.Context(), u); err != nil {
			return err
		}
		return s.ok(w, map[string]any{"ok": true, "active": active})
	}
}

func (s *Server) godVerifyEmail(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	u, err := s.Store.UserByID(r.Context(), r.PathValue("userId"))
	if err != nil {
		return notFound("User not found")
	}
	u.EmailVerified = true
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) godDeleteUser(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	return badRequest("Deleting users is not supported; deactivate instead")
}

func (s *Server) godTeams(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, err := s.Store.Teams(r.Context(), ws.ID, "", true)
	if err != nil {
		return err
	}
	return s.ok(w, teams)
}

func (s *Server) godTeam(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	t, err := s.Store.TeamByID(r.Context(), mustInt(r.PathValue("teamId")))
	if err != nil {
		return notFound("Team not found")
	}
	return s.ok(w, t)
}

func (s *Server) godTeamMembers(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	members, err := s.Store.TeamMembers(r.Context(), mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	return s.ok(w, members)
}

func (s *Server) godTeamProjects(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	projects, err := s.Store.TeamProjects(r.Context(), mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	return s.ok(w, projects)
}

func (s *Server) godProjects(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, "", true)
	if err != nil {
		return err
	}
	return s.ok(w, projects)
}

func (s *Server) godProject(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	p, err := s.Store.ProjectByID(r.Context(), mustInt(r.PathValue("projectId")))
	if err != nil {
		return notFound("Project not found")
	}
	return s.ok(w, p)
}

func (s *Server) godRoles(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, "", true)
	out := []store.Role{}
	for _, t := range teams {
		roles, _ := s.Store.Roles(r.Context(), t.ID)
		out = append(out, roles...)
	}
	return s.ok(w, out)
}

func (s *Server) godCreateRole(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	var in struct {
		TeamID int            `json:"teamId"`
		Name   string         `json:"name"`
		Perm   map[string]any `json:"permissions"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	id, err := s.Store.CreateRole(r.Context(), in.TeamID, in.Name, in.Perm)
	if err != nil {
		return err
	}
	role, _ := s.Store.RoleByID(r.Context(), id)
	return s.created(w, role)
}

func (s *Server) godUpdateRole(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	id, err := pathInt(r, "roleId")
	if err != nil {
		return err
	}
	var in struct {
		Name string         `json:"name"`
		Perm map[string]any `json:"permissions"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateRole(r.Context(), id, in.Name, in.Perm); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) godDeleteRole(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	id, err := pathInt(r, "roleId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteRole(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) godUpdates(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"version": s.Cfg.Version, "updateAvailable": false, "releases": []any{}})
}

func (s *Server) godScim(w http.ResponseWriter, r *http.Request) error {
	return s.getGodSetting("scim")(w, r)
}

func (s *Server) godScimGroups(w http.ResponseWriter, r *http.Request) error {
	return s.scimGroups(w, r)
}

func (s *Server) godScimProjects(w http.ResponseWriter, r *http.Request) error {
	return s.godProjects(w, r)
}

func (s *Server) godScimToken(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	token := "scim_" + security.Token(24)
	_ = s.Store.SetSetting(r.Context(), "scim:token", token)
	return s.ok(w, map[string]any{"token": token})
}

func (s *Server) godScimMappings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	var in any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	_ = s.Store.SetSetting(r.Context(), "scim:mappings:"+r.PathValue("groupId"), in)
	return s.ok(w, in)
}

func (s *Server) godEmailTest(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := s.Mail.Send(u.Email, "Itsaplan test email", "This is a test message from your Itsaplan instance.", ""); err != nil {
		return badRequest("Could not send email: %v", err)
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) godEmailPreview(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write([]byte(`<p>Hello {{name}},</p><p>This is a preview of an Itsaplan email.</p>`))
	return nil
}

// ---------------- SCIM ----------------

func (s *Server) scimServiceProviderConfig(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{
		"schemas":        []string{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"},
		"patch":          map[string]any{"supported": true},
		"bulk":           map[string]any{"supported": false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]any{"supported": true, "maxResults": 200},
		"changePassword": map[string]any{"supported": false},
		"sort":           map[string]any{"supported": true},
		"etag":           map[string]any{"supported": false},
	})
}

func (s *Server) scimResourceTypes(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"},
		"totalResults": 2, "Resources": []map[string]any{
			{"id": "User", "name": "User", "endpoint": "/scim/v2/Users"},
			{"id": "Group", "name": "Group", "endpoint": "/scim/v2/Groups"},
		}})
}

func (s *Server) scimSchemas(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"},
		"totalResults": 0, "Resources": []any{}})
}

func scimUser(u store.User) map[string]any {
	var username string
	if u.Username != nil {
		username = *u.Username
	}
	if username == "" {
		username = u.Email
	}
	return map[string]any{
		"schemas":  []string{"urn:ietf:params:scim:schemas:core:2.0:User"},
		"id":       u.ID,
		"userName": username,
		"name":     map[string]any{"formatted": u.Name},
		"emails":   []map[string]any{{"value": u.Email, "primary": true}},
		"active":   u.Active,
		"meta":     map[string]any{"resourceType": "User", "created": u.CreatedAt},
	}
}

func (s *Server) scimUsers(w http.ResponseWriter, r *http.Request) error {
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	out := []any{}
	for _, u := range users {
		out = append(out, scimUser(u))
	}
	return s.ok(w, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"},
		"totalResults": len(out), "itemsPerPage": len(out), "startIndex": 1, "Resources": out})
}

func (s *Server) scimCreateUser(w http.ResponseWriter, r *http.Request) error {
	var in struct {
		UserName string `json:"userName"`
		Name     struct {
			Formatted string `json:"formatted"`
		} `json:"name"`
		Emails []struct {
			Value string `json:"value"`
		} `json:"emails"`
		Active *bool `json:"active"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	email := in.UserName
	if len(in.Emails) > 0 {
		email = in.Emails[0].Value
	}
	if email == "" {
		return badRequest("userName is required")
	}
	pw, _ := security.HashPassword(security.Token(16))
	u := &store.User{ID: security.NewID(), Name: firstNonEmpty(in.Name.Formatted, email), Email: email,
		EmailVerified: true, Role: "member", Active: true, PasswordHash: &pw}
	if in.Active != nil {
		u.Active = *in.Active
	}
	if err := s.Store.CreateUser(r.Context(), u); err != nil {
		return err
	}
	return s.created(w, scimUser(*u))
}

func (s *Server) scimUserByPath(r *http.Request) (*store.User, error) {
	u, err := s.Store.UserByID(r.Context(), r.PathValue("id"))
	if err != nil {
		return nil, notFound("User not found")
	}
	return u, nil
}

func (s *Server) scimUser(w http.ResponseWriter, r *http.Request) error {
	u, err := s.scimUserByPath(r)
	if err != nil {
		return err
	}
	return s.ok(w, scimUser(*u))
}

func (s *Server) scimUpdateUser(w http.ResponseWriter, r *http.Request) error {
	u, err := s.scimUserByPath(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if v, ok := in["active"].(bool); ok {
		u.Active = v
	}
	if v, ok := in["displayName"].(string); ok && v != "" {
		u.Name = v
	}
	_ = s.Store.UpdateUser(r.Context(), u)
	return s.ok(w, scimUser(*u))
}

func (s *Server) scimDeleteUser(w http.ResponseWriter, r *http.Request) error {
	u, err := s.scimUserByPath(r)
	if err != nil {
		return err
	}
	u.Active = false
	_ = s.Store.UpdateUser(r.Context(), u)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) scimGroups(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, "", true)
	out := []any{}
	for _, t := range teams {
		out = append(out, map[string]any{
			"schemas":     []string{"urn:ietf:params:scim:schemas:core:2.0:Group"},
			"id":          fmt.Sprint(t.ID),
			"displayName": t.Name,
			"meta":        map[string]any{"resourceType": "Group"},
		})
	}
	return s.ok(w, map[string]any{"schemas": []string{"urn:ietf:params:scim:api:messages:2.0:ListResponse"},
		"totalResults": len(out), "Resources": out})
}

func (s *Server) scimCreateGroup(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	var in struct {
		DisplayName string `json:"displayName"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.DisplayName) == "" {
		return badRequest("displayName is required")
	}
	t := &store.Team{WorkspaceID: ws.ID, Name: in.DisplayName, Slug: security.Slug(in.DisplayName)}
	u, _ := s.requireUser(r)
	if err := s.Store.CreateTeam(r.Context(), t, u.ID); err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": fmt.Sprint(t.ID), "displayName": t.Name})
}

func (s *Server) scimGroup(w http.ResponseWriter, r *http.Request) error {
	t, err := s.Store.TeamByID(r.Context(), mustInt(r.PathValue("id")))
	if err != nil {
		return notFound("Group not found")
	}
	return s.ok(w, map[string]any{"id": fmt.Sprint(t.ID), "displayName": t.Name})
}

func (s *Server) scimUpdateGroup(w http.ResponseWriter, r *http.Request) error {
	return s.scimGroup(w, r)
}

func (s *Server) scimDeleteGroup(w http.ResponseWriter, r *http.Request) error {
	if err := s.Store.DeleteTeam(r.Context(), mustInt(r.PathValue("id"))); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- misc helpers ----------------

func (s *Server) apiEnv(key string) string { return os.Getenv(key) }
