package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"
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

	// webhooks are registered by registerBackendC (signature verification,
	// delivery de-duplication and SSRF validation live in backend_c_webhooks.go).

	// boards
	mux.HandleFunc("GET /boards", s.h(s.listBoards))
	mux.HandleFunc("GET /boards/{boardId}", s.h(s.getBoard))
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
	mux.HandleFunc("PUT /attachments/{publicId}", s.h(s.replaceAttachment))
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
	// git accounts are registered by registerBackendC (provider API + encrypted
	// tokens live in backend_c_integrations.go).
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

	// platform integrations (Slack/Discord/Telegram accounts) are registered by
	// registerBackendC. Push notifications stay here.
	mux.HandleFunc("GET /push/config", s.h(s.pushConfig))
	mux.HandleFunc("GET /push/subscriptions", s.h(s.pushSubscriptions))
	mux.HandleFunc("POST /push/subscriptions", s.h(s.pushSubscribe))
	mux.HandleFunc("DELETE /push/subscriptions", s.h(s.pushUnsubscribe))

	// docs and discovery; MCP + its OAuth metadata are registered by registerBackendC.
	mux.HandleFunc("GET /", s.h(s.rootCheck))
	mux.HandleFunc("GET /docs", s.h(s.apiDocs))
	mux.HandleFunc("GET /docs/json", s.h(s.openapi))
	// Unknown better-auth paths answer a JSON 404 instead of a fake success.
	// Registered per method so the OPTIONS preflight routes stay more specific.
	for _, prefix := range []string{"/api/auth/{rest...}", "/auth/{rest...}"} {
		for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			mux.HandleFunc(method+" "+prefix, s.h(s.authCompat))
		}
	}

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
		"email-settings", "email-templates", "embed-sites", "google-settings",
		"hotkey-settings", "job-settings", "oidc-settings", "project-defaults", "sharing-settings",
		"storage-settings", "telegram-settings"} {
		k := key
		mux.HandleFunc("GET /god/"+k, s.h(s.getGodSetting(k)))
		mux.HandleFunc("PUT /god/"+k, s.h(s.saveGodSetting(k)))
	}
	mux.HandleFunc("POST /god/email-settings/test", s.h(s.godEmailTest))
	mux.HandleFunc("POST /god/email-templates/preview", s.h(s.godEmailPreview))
	mux.HandleFunc("POST /god/email-templates/test", s.h(s.godEmailTest))

	// SCIM 2.0 is registered by registerBackendC (bearer token auth lives in scim.go).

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
	mux.HandleFunc("GET /projects/{projectRef}/issue-templates/{templateId}", s.h(s.getIssueTemplate))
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
	mux.HandleFunc("GET /teams/{teamId}/roles/{roleId}", s.h(s.getRole))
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
	mux.HandleFunc("GET /teams/{teamId}/mcp", s.h(s.webGetTeamMCP))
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
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim", s.h(s.workspaceSCIM))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}/scim", s.h(s.saveWorkspaceSCIM))
	mux.HandleFunc("POST /workspaces/{workspaceId}/scim/token", s.h(s.workspaceScimToken))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/groups", s.h(s.workspaceScimGroups))
	mux.HandleFunc("GET /workspaces/{workspaceId}/scim/projects", s.h(s.workspaceScimProjects))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/scim/groups/{groupId}/mappings", s.h(s.workspaceScimMappings))

	// issue extras
	mux.HandleFunc("GET /issues/{issueId}/timeline/items", s.h(s.issueTimelineItems))
	mux.HandleFunc("POST /issues/{issueId}/development", s.h(s.linkIssueDevelopment))
	mux.HandleFunc("POST /issues/{issueId}/development/pull-requests", s.h(s.linkIssueDevelopment))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories", s.h(s.issueDevRepositories))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories/{repositoryId}/branches", s.h(s.issueDevBranches))
	mux.HandleFunc("GET /issues/{issueId}/development/repositories/{repositoryId}/pull-requests", s.h(s.issueDevPullRequests))
	mux.HandleFunc("POST /issues/{issueId}/actions/{actionId}", s.h(s.applyIssueAction))
	// CSV/JSON issue import drafts. These are NOT import jobs: /imports/{id}
	// addresses an issue_import draft (see backend_c_imports.go).
	mux.HandleFunc("POST /projects/{projectRef}/imports", s.h(s.createIssueImport))
	mux.HandleFunc("GET /imports/{importId}", s.h(s.getIssueImport))
	mux.HandleFunc("POST /imports/{importId}/confirm", s.h(s.confirmIssueImport))
	mux.HandleFunc("POST /imports/{importId}/cancel", s.h(s.cancelIssueImport))
	mux.HandleFunc("GET /import-jobs/{id}", s.h(s.getImportJob))
	mux.HandleFunc("GET /import-jobs/{id}/log", s.h(s.getImportJobLog))
	mux.HandleFunc("POST /import-jobs/{id}/{action}", s.h(s.importJobAction("")))
}

// ---------------- notifications ----------------

func notificationQueryFromRequest(r *http.Request) store.NotificationQuery {
	q := r.URL.Query()
	nq := store.NotificationQuery{
		Limit:          queryInt(r, "limit", 30),
		FromUserID:     strings.TrimSpace(q.Get("from")),
		IncludeRead:    q.Get("includeRead") != "false",
		IncludeSnoozed: q.Get("includeSnoozed") == "true",
	}
	if raw := q.Get("cursor"); raw != "" {
		var cur struct {
			TS string `json:"ts"`
			ID int    `json:"id"`
		}
		if err := json.Unmarshal([]byte(raw), &cur); err == nil && cur.ID > 0 {
			if ts, err := time.Parse(time.RFC3339Nano, cur.TS); err == nil {
				nq.CursorTs = &ts
				nq.CursorID = cur.ID
			}
		}
	}
	if v := q.Get("types"); v != "" {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				nq.Types = append(nq.Types, part)
			}
		}
	}
	if v := q.Get("projectId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			nq.ProjectID = &n
		}
	}
	for _, part := range strings.Split(q.Get("projectIds"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
			nq.ProjectIDs = append(nq.ProjectIDs, n)
		}
	}
	for _, part := range strings.Split(q.Get("teamIds"), ",") {
		if n, err := strconv.Atoi(strings.TrimSpace(part)); err == nil && n > 0 {
			nq.TeamIDs = append(nq.TeamIDs, n)
		}
	}
	if v := q.Get("workspaceId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			nq.WorkspaceID = &n
		}
	}
	if q.Get("unread") == "1" || q.Get("unread") == "true" {
		nq.UnreadOnly = true
	}
	return nq
}

func (s *Server) listNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	items, nextCursor, err := s.Store.InboxNotifications(r.Context(), u.ID, notificationQueryFromRequest(r))
	if err != nil {
		return err
	}
	if items == nil {
		items = []map[string]any{}
	}
	return s.ok(w, map[string]any{"items": items, "nextCursor": nextCursor})
}

func (s *Server) unreadNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	n, err := s.Store.UnreadNotificationsCount(r.Context(), u.ID, notificationQueryFromRequest(r))
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"unread": n})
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
	if !s.Store.NotificationExistsForUser(r.Context(), id, u.ID) {
		return notFound("Notification not found")
	}
	if err := s.Store.MarkNotificationRead(r.Context(), id, u.ID, read); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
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
		Until   *string `json:"until"`
		Minutes int     `json:"minutes"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if !s.Store.NotificationExistsForUser(r.Context(), id, u.ID) {
		return notFound("Notification not found")
	}
	if in.Until == nil || strings.TrimSpace(*in.Until) == "" {
		if in.Minutes > 0 {
			until := time.Now().Add(time.Duration(in.Minutes) * time.Minute)
			if err := s.Store.SnoozeNotification(r.Context(), id, u.ID, until); err != nil {
				return err
			}
			w.WriteHeader(http.StatusNoContent)
			return nil
		}
		if err := s.Store.ClearNotificationSnooze(r.Context(), id, u.ID); err != nil {
			return err
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	until, err := time.Parse(time.RFC3339Nano, *in.Until)
	if err != nil {
		if t2, e2 := time.Parse(time.RFC3339, *in.Until); e2 == nil {
			until = t2
		} else {
			return badRequest("Invalid snooze time")
		}
	}
	if err := s.Store.SnoozeNotification(r.Context(), id, u.ID, until); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) readAllNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var body struct {
		ProjectID      *int     `json:"projectId"`
		ProjectIDs     []int    `json:"projectIds"`
		TeamIDs        []int    `json:"teamIds"`
		WorkspaceID    *int     `json:"workspaceId"`
		Types          []string `json:"types"`
		From           string   `json:"from"`
		IncludeRead    *bool    `json:"includeRead"`
		IncludeSnoozed *bool    `json:"includeSnoozed"`
	}
	_ = decodeJSON(r, &body)
	q := store.NotificationQuery{ProjectID: body.ProjectID, ProjectIDs: body.ProjectIDs, TeamIDs: body.TeamIDs,
		WorkspaceID: body.WorkspaceID, Types: body.Types, FromUserID: body.From, IncludeRead: true, IncludeSnoozed: true}
	if body.IncludeRead != nil {
		q.IncludeRead = *body.IncludeRead
	}
	if body.IncludeSnoozed != nil {
		q.IncludeSnoozed = *body.IncludeSnoozed
	}
	count, err := s.Store.MarkNotificationsRead(r.Context(), u.ID, q)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"count": count})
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
	if !s.Store.NotificationExistsForUser(r.Context(), id, u.ID) {
		return notFound("Notification not found")
	}
	if err := s.Store.DeleteNotification(r.Context(), id, u.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) clearNotifications(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	q := r.URL.Query()
	scope := q.Get("scope")
	if scope == "" {
		scope = "read"
	}
	nq := notificationQueryFromRequest(r)
	nq.IncludeRead = q.Get("includeRead") != "false"
	nq.IncludeSnoozed = q.Get("includeSnoozed") != "false"
	if rawTypes := q.Get("types"); rawTypes != "" {
		for _, part := range strings.Split(rawTypes, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				switch part {
				case "assigned", "mentioned", "commented", "state_changed", "reacted", "join_request":
				default:
					return badRequest("Invalid notification type")
				}
			}
		}
	}
	count, err := s.Store.DeleteNotificationsByScope(r.Context(), u.ID, scope, nq)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"count": count})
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
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return badRequest("could not read webhook body")
	}
	if err := verifyWebhookSignature(r, wb.Secret, body); err != nil {
		return err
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
	out := make([]map[string]any, 0, len(items))
	for _, b := range items {
		b["workspaceId"] = ws.ID
		b["filters"] = map[string]any{}
		b["display"] = map[string]any{}
		b["teamIds"] = []int{}
		b["projectIds"] = []int{}
		b["favorite"] = false
		b["isPrivate"] = false
		out = append(out, b)
	}
	return s.ok(w, out)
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
	if !s.canAccessWorkspace(r, u, ws) {
		return forbidden("You may not create a board in this workspace")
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

func (s *Server) getBoard(w http.ResponseWriter, r *http.Request) error {
	b, err := s.boardForRequest(r)
	if err != nil {
		return err
	}
	return s.ok(w, b)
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
	out, err := s.enableViewShare(r, v, nil, jsonOpt[string]{})
	if err != nil {
		return err
	}
	return s.ok(w, out)
}

func (s *Server) unshareView(w http.ResponseWriter, r *http.Request) error {
	v, err := s.viewForRequest(r)
	if err != nil {
		return err
	}
	if err := s.Store.ShareView(r.Context(), v.ID, nil, false, nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- shares ----------------

func (s *Server) projectShares(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	shares, err := s.Store.ProjectShares(r.Context(), p.ID)
	if err != nil {
		return err
	}
	// The public shares page reads canRevoke before it lists anything.
	canManage := s.canManageProject(r, u, p)
	shares["canRevoke"] = map[string]bool{"issues": canManage, "views": canManage, "documents": canManage}
	return s.ok(w, shares)
}

func (s *Server) clearProjectShares(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	revoked, err := s.Store.ClearProjectShares(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"revoked": revoked})
}

func (s *Server) issueShareDocuments(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	docs, err := s.Store.IssueDocumentShares(r.Context(), x.ID)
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
	bundle, err := s.publicIssueBundle(r, x, x.ShareExtended, true, nil)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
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
	bundle, err := s.publicIssueBundle(r, sub, x.ShareExtended, false, nil)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
}

func (s *Server) publicDocumentIssue(w http.ResponseWriter, r *http.Request) error {
	bundle, err := s.sharedDocumentBundle(r, r.PathValue("token"), 0)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	named := map[int]bool{}
	if list, ok := bundle["issues"].([]map[string]any); ok {
		for _, m := range list {
			named[shareInt(m["id"])] = true
		}
	}
	if !named[id] {
		return notFound("Issue not found")
	}
	x, err := s.Store.IssueByID(r.Context(), id)
	if err != nil {
		return notFound("Issue not found")
	}
	out, err := s.publicIssueBundle(r, x, false, false, named)
	if err != nil {
		return err
	}
	return s.ok(w, out)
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
	bundle, err := s.publicViewBundle(r, v, p)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
}

func (s *Server) publicViewIssue(w http.ResponseWriter, r *http.Request) error {
	v, err := s.Store.ViewByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("View not found")
	}
	p, err := s.Store.ProjectByID(r.Context(), v.ProjectID)
	if err != nil {
		return notFound("View not found")
	}
	id, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	issues, err := s.sharedViewIssues(r.Context(), v, p)
	if err != nil {
		return err
	}
	shown := map[int]bool{}
	var found *store.IssueWithMeta
	for i := range issues {
		shown[issues[i].ID] = true
		if issues[i].ID == id {
			found = &issues[i]
		}
	}
	if found == nil {
		return notFound("Issue not found")
	}
	bundle, err := s.publicIssueBundle(r, found, v.ShareExtended, false, shown)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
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
	issues, _ := s.sharedViewIssues(r.Context(), v, p)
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
		da, dk, derr := s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
		if derr != nil {
			return notFound("Attachment not found")
		}
		return s.serveBlob(w, r, dk, da.Filename, da.ContentType, true)
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, true)
}

// replaceAttachment swaps the bytes behind an attachment, keeping its public
// id and so its URL: an edited image stays the same attachment and every embed
// of it shows the new version. The row moves to the new object before the old
// one is dropped; a failed object delete only orphans bytes.
func (s *Server) replaceAttachment(w http.ResponseWriter, r *http.Request) error {
	publicID := r.PathValue("publicId")
	existing, oldKey, err := s.Store.AttachmentByPublicID(r.Context(), publicID)
	if err != nil {
		return notFound("Attachment not found")
	}
	x, err := s.Store.IssueByID(r.Context(), existing.IssueID)
	if err != nil {
		return notFound("Attachment not found")
	}
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return err
	}
	if err := r.ParseMultipartForm(maxAttachment); err != nil {
		return badRequest("Upload a file up to 25 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("No file uploaded (form field \"file\")")
	}
	defer file.Close()
	filename := strings.TrimSpace(header.Filename)
	if filename == "" {
		filename = existing.Filename
	}
	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	key, size, err := s.Storage.Save(file, filename)
	if err != nil {
		return err
	}
	if size == 0 {
		_ = s.Storage.Delete(key)
		return badRequest("Uploaded file is empty")
	}
	att, err := s.Store.ReplaceAttachmentContent(r.Context(), publicID, key, filename, ct, size)
	if err != nil {
		// The row still points at the old object: drop the new bytes.
		_ = s.Storage.Delete(key)
		return err
	}
	_ = s.Storage.Delete(oldKey)
	return s.ok(w, att)
}

func (s *Server) rawInitiativeAttachment(w http.ResponseWriter, r *http.Request) error {
	a, key, err := s.Store.InitiativeAttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	return s.serveBlob(w, r, key, a.Filename, a.ContentType, true)
}

func (s *Server) deleteInitiativeAttachment(w http.ResponseWriter, r *http.Request) error {
	a, _, err := s.Store.InitiativeAttachmentByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	x, err := s.Store.InitiativeByID(r.Context(), a.IssueID)
	if err != nil {
		return notFound("Attachment not found")
	}
	// Deleting needs the same access the initiative read does; the unguessable
	// public id alone is not a capability to remove data.
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return err
	}
	key, err := s.Store.DeleteInitiativeAttachment(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Attachment not found")
	}
	_ = s.Storage.Delete(key)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) avatarRaw(w http.ResponseWriter, r *http.Request) error {
	id := r.PathValue("id")
	if s.serveOrgAvatar(w, r, id) {
		return nil
	}
	u, err := s.Store.UserByID(r.Context(), id)
	if err != nil || u.Image == nil || *u.Image == "" {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return nil
	}
	img := *u.Image
	if strings.HasPrefix(img, "data:") || strings.HasPrefix(img, "http://") || strings.HasPrefix(img, "https://") {
		http.Redirect(w, r, img, http.StatusFound)
		return nil
	}
	if strings.HasPrefix(img, "/") {
		// Already a public path. Never redirect back into this same route.
		if img == r.URL.Path || strings.HasPrefix(img, "/avatars/"+id+"/") {
			http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
			return nil
		}
		http.Redirect(w, r, img, http.StatusFound)
		return nil
	}
	f, ct, err := s.Storage.Open(img)
	if err != nil {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return nil
	}
	defer f.Close()
	if ct == "" || ct == "application/octet-stream" {
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		ct = http.DetectContentType(head[:n])
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
			return nil
		}
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// The URL is stable per user, so it must not be cached as immutable: a new
	// upload replaces the bytes behind it.
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	http.ServeContent(w, r, "avatar", time.Now(), f)
	return nil
}

func (s *Server) uploadAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	return s.saveAvatar(w, r, u)
}

func (s *Server) deleteAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if err := s.clearAvatar(r, u); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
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
	prefs, err := s.Store.PreferenceMap(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, normalizePreferences(prefs))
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
	if tz, ok := in["timezone"].(string); ok && tz != "" {
		if _, err := time.LoadLocation(tz); err != nil {
			return badRequest("Unknown timezone")
		}
	}
	if err := s.Store.UpdatePreferenceMap(r.Context(), u.ID, in); err != nil {
		return err
	}
	prefs, err := s.Store.PreferenceMap(r.Context(), u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, normalizePreferences(prefs))
}

func notificationEventDefaults(enabled bool) map[string]any {
	return map[string]any{
		"assigned": enabled, "mentioned": enabled, "commented": enabled,
		"state_changed": enabled, "reacted": enabled,
	}
}

func notificationDefaultsMap(saved map[string]any) map[string]any {
	events := func(key string) map[string]any {
		if m, ok := saved[key].(map[string]any); ok {
			out := notificationEventDefaults(true)
			for k, v := range m {
				out[k] = v
			}
			return out
		}
		return notificationEventDefaults(true)
	}
	return map[string]any{
		"emailEvents":    events("emailEvents"),
		"telegramEvents": events("telegramEvents"),
		"slackEvents":    events("slackEvents"),
		"discordEvents":  events("discordEvents"),
		"pushEvents":     events("pushEvents"),
	}
}

func notificationPrefsShape(saved map[string]any) map[string]any {
	return map[string]any{
		"defaults": notificationDefaultsMap(saved),
		"projects": []any{},
	}
}

func (s *Server) accountNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	saved := s.Store.UserNotificationDefaults(r.Context(), u.ID)
	projects, _ := s.Store.UserProjectNotificationPreferences(r.Context(), u.ID)
	outProjects := []map[string]any{}
	for _, p := range projects {
		var prefs any
		if p.Preferences != nil {
			prefs = p.Preferences
		}
		outProjects = append(outProjects, map[string]any{
			"id": p.ID, "name": p.Name,
			"team":        map[string]any{"id": p.TeamID, "name": p.TeamName},
			"slackTeamId": p.SlackTeamID, "discord": p.Discord,
			"preferences": prefs,
		})
	}
	return s.ok(w, map[string]any{"defaults": notificationDefaultsMap(saved), "projects": outProjects})
}

func (s *Server) updateAccountNotificationPreferences(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Defaults      map[string]any `json:"defaults"`
		ResetProjects bool           `json:"resetProjects"`
		Projects      []struct {
			ProjectID   int            `json:"projectId"`
			Preferences map[string]any `json:"preferences"`
		} `json:"projects"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	saved := s.Store.UserNotificationDefaults(r.Context(), u.ID)
	if in.Defaults != nil {
		for _, k := range []string{"emailEvents", "telegramEvents", "slackEvents", "discordEvents", "pushEvents"} {
			if v, ok := in.Defaults[k]; ok {
				saved[k] = v
			}
		}
		if err := s.Store.SaveUserNotificationDefaults(r.Context(), u.ID, saved); err != nil {
			return err
		}
	}
	if in.ResetProjects {
		if err := s.Store.ResetProjectNotificationPreferences(r.Context(), u.ID); err != nil {
			return err
		}
	}
	for _, pr := range in.Projects {
		if pr.ProjectID <= 0 {
			continue
		}
		if err := s.Store.SetProjectNotificationPreferences(r.Context(), u.ID, pr.ProjectID, pr.Preferences); err != nil {
			return err
		}
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) connectedApps(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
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
	items, err := s.receivedInviteMaps(r, u.Email)
	if err != nil {
		return err
	}
	page := queryInt(r, "page", 1)
	pageSize := queryInt(r, "pageSize", 50)
	total := len(items)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	return s.ok(w, webPage(items[start:end], total, page, pageSize))
}

func (s *Server) teamInviteInfo(w http.ResponseWriter, r *http.Request) error {
	m, err := s.inviteViewMap(r, r.PathValue("token"))
	if err != nil {
		return err
	}
	return s.ok(w, m)
}

func (s *Server) acceptTeamInvite(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	v, err := s.Store.InviteContextByToken(r.Context(), r.PathValue("token"))
	if err != nil || v.Status != "pending" {
		return notFound("Invite not found")
	}
	if !strings.EqualFold(v.Email, u.Email) {
		return forbidden("This invite was sent to a different email")
	}
	if _, err := s.Store.RespondInvite(r.Context(), v.ID, u.ID, "accepted"); err != nil {
		return err
	}
	return s.ok(w, acceptedInviteMap(v))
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
	out := map[string]any{}
	if raw, err := s.Store.Setting(r.Context(), "hotkey-settings"); err == nil && raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return s.ok(w, out)
}

var defaultHotkeys = []map[string]any{
	{"keys": []string{"c"}, "action": "Create issue"},
	{"keys": []string{"g", "b"}, "action": "Go to board"},
	{"keys": []string{"g", "i"}, "action": "Go to inbox"},
	{"keys": []string{"/"}, "action": "Search"},
	{"keys": []string{"?"}, "action": "Keyboard shortcuts"},
}

func (s *Server) storageSettings(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	maxMB := int(s.Cfg.MaxUploadSize >> 20)
	if maxMB <= 0 {
		maxMB = 50
	}
	return s.ok(w, map[string]any{
		"maxAttachmentMb": maxMB, "maxAvatarMb": 5,
		"attachmentMimeTypes": []string{}, "projectQuotaMb": 0,
	})
}

func (s *Server) apiDocsSettings(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, map[string]any{"visible": true})
}

func (s *Server) inviteSearch(w http.ResponseWriter, r *http.Request) error {
	enabled := true
	if raw, err := s.Store.Setting(r.Context(), "auth-settings"); err == nil && raw != nil {
		var cfg map[string]any
		if json.Unmarshal(raw, &cfg) == nil {
			if v, ok := cfg["inviteSearch"].(bool); ok {
				enabled = v
			}
		}
	}
	return s.ok(w, map[string]any{"enabled": enabled})
}

func (s *Server) permissionCatalog(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	actions := []string{"create", "read", "edit", "delete"}
	resources := make([]map[string]any, 0, len(webPermissionResources))
	for _, key := range webPermissionResources {
		resources = append(resources, map[string]any{"key": key, "actions": actions})
	}
	return s.ok(w, map[string]any{"resources": resources, "actions": actions})
}

func (s *Server) linkPreviews(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
}

// embedSites answers the web proxy's CSP lookup, which reads `.origins` and
// spreads it into the frame-ancestors directive. The setting is stored as a
// bare list by older builds and as {origins:[...]} by god mode, so both are
// normalized to the object shape the web app expects.
func (s *Server) embedSites(w http.ResponseWriter, r *http.Request) error {
	origins := []string{}
	for _, key := range []string{"god:embed-sites", "embed-sites"} {
		v, err := s.Store.Setting(r.Context(), key)
		if err != nil || v == nil {
			continue
		}
		var stored any
		if json.Unmarshal(v, &stored) != nil {
			continue
		}
		if m, ok := stored.(map[string]any); ok {
			stored = m["origins"]
		}
		list, ok := stored.([]any)
		if !ok {
			continue
		}
		for _, item := range list {
			if origin, ok := item.(string); ok && origin != "" {
				origins = append(origins, origin)
			}
		}
		break
	}
	return s.ok(w, map[string]any{"origins": origins})
}

func (s *Server) syncRev(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	raw := strings.TrimSpace(r.URL.Query().Get("scopes"))
	if raw == "" {
		return badRequest("scopes is required")
	}
	scopes := []string{}
	for _, sc := range strings.Split(raw, ",") {
		sc = strings.TrimSpace(sc)
		if sc != "" {
			scopes = append(scopes, sc)
		}
	}
	if len(scopes) > 20 {
		return badRequest("At most 20 scopes per request")
	}
	revs := map[string]string{}
	for _, sc := range scopes {
		revs[sc] = "0"
	}
	return s.ok(w, map[string]any{"revs": revs, "rev": time.Now().Unix(), "serverTime": time.Now().UTC()})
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
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	pub := strings.TrimSpace(s.Cfg.VAPIDPublicKey)
	if pub == "" {
		key, _ := s.Store.Setting(r.Context(), "vapid-public-key")
		if key != nil {
			_ = json.Unmarshal(key, &pub)
		}
	}
	var publicKey any
	if pub != "" {
		publicKey = pub
	}
	return s.ok(w, map[string]any{"enabled": pub != "", "publicKey": publicKey})
}

func (s *Server) pushSubscriptions(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	subs, err := s.Store.ListPushSubscriptions(r.Context(), u.ID)
	if err != nil {
		return err
	}
	if subs == nil {
		subs = []store.PushSubscriptionRow{}
	}
	return s.ok(w, subs)
}

func (s *Server) pushSubscribe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Endpoint string `json:"endpoint"`
		Keys     struct {
			P256dh string `json:"p256dh"`
			Auth   string `json:"auth"`
		} `json:"keys"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Endpoint) == "" || in.Keys.P256dh == "" || in.Keys.Auth == "" {
		return badRequest("Invalid push subscription")
	}
	pub := strings.TrimSpace(s.Cfg.VAPIDPublicKey)
	if pub == "" {
		key, _ := s.Store.Setting(r.Context(), "vapid-public-key")
		if key != nil {
			_ = json.Unmarshal(key, &pub)
		}
	}
	saved, err := s.Store.SavePushSubscription(r.Context(), u.ID, in.Endpoint, in.Keys.P256dh, in.Keys.Auth, pub)
	if err != nil {
		return badRequest("Push subscription belongs to another account")
	}
	return s.created(w, saved)
}

func (s *Server) pushUnsubscribe(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		Endpoint string `json:"endpoint"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Endpoint) == "" {
		return badRequest("endpoint is required")
	}
	if err := s.Store.DeletePushSubscription(r.Context(), u.ID, in.Endpoint); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- docs + discovery ----------------

func (s *Server) rootCheck(w http.ResponseWriter, r *http.Request) error {
	// GET / is the mux's catch-all: only the root itself is a health check.
	// Anything else that reached it is an unknown API path, which upstream
	// answers with 404 rather than a 200 health payload.
	if r.URL.Path != "/" {
		return notFound("Not found")
	}
	return s.ok(w, map[string]any{"ok": true, "name": s.Cfg.AppName, "version": s.Cfg.Version})
}

// apiDocsVisible mirrors upstream's docs gate: the audience setting decides
// whether every authenticated account may read the API docs or only instance
// admins may.
func (s *Server) apiDocsVisible(r *http.Request, u *store.User) bool {
	audience := "everyone"
	if raw, err := s.Store.Setting(r.Context(), "god:api-docs-settings"); err == nil && raw != nil {
		var cfg map[string]any
		if json.Unmarshal(raw, &cfg) == nil {
			if v, ok := cfg["audience"].(string); ok && v != "" {
				audience = v
			}
		}
	}
	return audience == "everyone" || (audience == "god" && (u.Role == "admin" || u.Role == "owner"))
}

// requireAPIDocs refuses an anonymous caller and an account the instance has
// not opened the API docs to, as upstream does on /docs, /docs/json and the
// better-auth reference pages.
func (s *Server) requireAPIDocs(r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.apiDocsVisible(r, u) {
		return forbidden("The API docs are not open to you on this instance")
	}
	return nil
}

func (s *Server) apiDocs(w http.ResponseWriter, r *http.Request) error {
	if err := s.requireAPIDocs(r); err != nil {
		return err
	}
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
	if err := s.requireAPIDocs(r); err != nil {
		return err
	}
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
	// Only paths better-auth does not know reach this catch-all. Answering
	// success for them would hide a typo or a removed endpoint.
	return notFound("Not found")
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
	if _, ok := s.mcpAuthenticate(r); !ok {
		return s.mcpUnauthorized(w)
	}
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
		out := s.godSettingDefaults(key)
		if raw, err := s.Store.Setting(r.Context(), "god:"+key); err == nil && raw != nil {
			var saved any
			if json.Unmarshal(raw, &saved) == nil {
				out = mergeGodSettingDefaults(out, saved)
			}
		}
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
		// The web app sends a patch: merge it over what is stored so fields it
		// left out (and secrets it never received) survive, and answer with the
		// full shape it renders from.
		out := s.godSettingDefaults(key)
		if raw, err := s.Store.Setting(r.Context(), "god:"+key); err == nil && raw != nil {
			var saved any
			if json.Unmarshal(raw, &saved) == nil {
				out = mergeGodSettingDefaults(out, saved)
			}
		}
		out = mergeGodSettingDefaults(out, in)
		if err := s.Store.SetSetting(r.Context(), "god:"+key, out); err != nil {
			return err
		}
		return s.ok(w, out)
	}
}

// adminPage wraps an instance-admin list in the paged shape the god-mode
// tables read: {items, total, page, pageSize}. "data" is kept as an alias for
// clients written against the earlier wrapper.
func adminPage[T any](all []T, page, pageSize int) map[string]any {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 25
	}
	total := len(all)
	start := (page - 1) * pageSize
	if start > total {
		start = total
	}
	end := start + pageSize
	if end > total {
		end = total
	}
	items := all[start:end]
	return map[string]any{"items": items, "data": items, "total": total, "page": page, "pageSize": pageSize}
}

// instanceUser is one row of the god-mode account table: the stored user plus
// the fields the instance user list reads.
type instanceUser struct {
	store.User
	Providers    []string `json:"providers"`
	ProjectCount int      `json:"projectCount"`
	ActiveLock   *string  `json:"activeLock"`
}

func (s *Server) godUsers(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	users, err := s.Store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	kind := r.URL.Query().Get("kind")
	out := make([]instanceUser, 0, len(users))
	for _, u := range users {
		if kind == "human" && u.IsAgent {
			continue
		}
		if kind == "agent" && !u.IsAgent {
			continue
		}
		providers := []string{}
		if u.PasswordHash != nil {
			providers = append(providers, "credential")
		}
		reachable, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, false)
		if err != nil {
			return err
		}
		out = append(out, instanceUser{User: u, Providers: providers, ProjectCount: len(reachable)})
	}
	return s.ok(w, adminPage(out, queryInt(r, "page", 1), queryInt(r, "pageSize", 25)))
}

func (s *Server) godUser(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	u, err := s.Store.UserByID(r.Context(), r.PathValue("userId"))
	if err != nil {
		return notFound("User not found")
	}
	u.Image = userImage(u)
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
	return s.ok(w, adminPage(teams, queryInt(r, "page", 1), queryInt(r, "pageSize", 25)))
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
	out := make([]map[string]any, 0, len(members))
	for _, m := range members {
		role := m.MemberRole
		if role == "admin" {
			role = "owner"
		}
		if m.User.IsAgent {
			role = "agent"
		}
		out = append(out, map[string]any{
			"userId": m.User.ID, "id": m.User.ID, "name": m.User.Name, "email": m.User.Email,
			"image": store.AvatarImage(m.User.ID, m.User.Image), "role": role, "teamRole": role,
			"globalRole": m.User.Role, "isAgent": m.User.IsAgent, "username": m.User.Username,
			"joinedAt": m.JoinedAt,
		})
	}
	return s.ok(w, adminPage(out, queryInt(r, "page", 1), queryInt(r, "pageSize", 25)))
}

func (s *Server) godTeamProjects(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	projects, err := s.Store.TeamProjects(r.Context(), mustInt(r.PathValue("teamId")))
	if err != nil {
		return err
	}
	return s.ok(w, adminPage(projects, queryInt(r, "page", 1), queryInt(r, "pageSize", 25)))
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
	return s.ok(w, adminPage(projects, queryInt(r, "page", 1), queryInt(r, "pageSize", 25)))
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
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"version": s.Cfg.Version, "updateAvailable": false, "releases": []any{}})
}

func (s *Server) godScim(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	raw, _ := s.Store.Setting(r.Context(), "god:scim")
	out := map[string]any{}
	if raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	// Never echo secrets that may have been stored in the settings blob.
	for k := range out {
		if sensitiveSettingKey(k) {
			delete(out, k)
		}
	}
	return s.ok(w, out)
}

func (s *Server) godScimGroups(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	groups, err := s.ScimAdminGroups(r, nil)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"resources": groups, "totalResults": len(groups)})
}

func (s *Server) godScimProjects(w http.ResponseWriter, r *http.Request) error {
	return s.godProjects(w, r)
}

// godScimToken mints an instance-wide SCIM token. Only the hash is stored; the
// plaintext is returned exactly once so the admin can copy it.
func (s *Server) godScimToken(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireAdmin(w, r); err != nil {
		return err
	}
	token, err := s.StoreScimToken(r, nil)
	if err != nil {
		return err
	}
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
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	if groupID == "" {
		return badRequest("groupId is required")
	}
	if _, err := s.Store.ScimGroupByID(r.Context(), groupID); err != nil {
		return notFound("Group not found")
	}
	if err := s.Store.SetScimGroupMapping(r.Context(), groupID, in); err != nil {
		return err
	}
	return s.ok(w, in)
}

// workspaceScimToken mints a SCIM token scoped to one workspace. Workspace
// admins only; the plaintext is shown once and never stored.
func (s *Server) workspaceScimToken(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	token, err := s.StoreScimToken(r, &ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": token, "workspaceId": ws.ID})
}

func (s *Server) workspaceScimGroups(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	groups, err := s.ScimAdminGroups(r, &ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"resources": groups, "totalResults": len(groups)})
}

func (s *Server) workspaceScimProjects(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, true)
	if err != nil {
		return err
	}
	return s.ok(w, projects)
}

func (s *Server) workspaceScimMappings(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace admins can manage SCIM")
	}
	groupID := strings.TrimSpace(r.PathValue("groupId"))
	g, err := s.Store.ScimGroupByID(r.Context(), groupID)
	if err != nil {
		return notFound("Group not found")
	}
	if g.WorkspaceID == nil || *g.WorkspaceID != ws.ID {
		return notFound("Group not found")
	}
	var in any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetScimGroupMapping(r.Context(), groupID, in); err != nil {
		return err
	}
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

// mustInt converts a path segment to an int, returning 0 when it is not numeric.
func mustInt(v string) int {
	n, _ := strconv.Atoi(v)
	return n
}
