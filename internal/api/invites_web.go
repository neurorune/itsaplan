package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// inviteRole is the project role an invite grants, null for a team-only invite.
func inviteRole(v *store.InviteContext) any {
	if v.ProjectID != nil && v.ProjectRole != nil && *v.ProjectRole != "" {
		return *v.ProjectRole
	}
	return nil
}

func inviteTeamRef(v *store.InviteContext) string {
	if v.TeamSlug != "" {
		return v.TeamSlug
	}
	return strconv.Itoa(v.TeamID)
}

// receivedInviteMaps builds the ReceivedInvite rows of /me/invites.
func (s *Server) receivedInviteMaps(r *http.Request, email string) ([]map[string]any, error) {
	rows, err := s.Store.InviteContextsForEmail(r.Context(), email)
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for i := range rows {
		v := &rows[i]
		out = append(out, map[string]any{
			"token": v.Token, "workspaceId": v.WorkspaceID, "workspaceName": v.WorkspaceName,
			"workspaceColor": v.WorkspaceColor, "workspaceImage": orgAvatarURL("workspace", v.WorkspaceID, v.WorkspaceImage),
			"teamName": v.TeamName, "teamImage": v.TeamImage,
			"projectKey": v.ProjectKey, "projectName": v.ProjectName,
			"teamRole": v.TeamRole, "role": inviteRole(v), "roleName": v.RoleName,
			"invitedByName": v.InvitedByName, "createdAt": v.CreatedAt, "expiresAt": v.ExpiresAt,
		})
	}
	return out, nil
}

// inviteViewMap builds the InviteView of /invites/{token}.
func (s *Server) inviteViewMap(r *http.Request, token string) (map[string]any, error) {
	v, err := s.Store.InviteContextByToken(r.Context(), token)
	if err != nil {
		return nil, notFound("Invite not found")
	}
	expired := v.ExpiresAt != nil && v.ExpiresAt.Before(time.Now())
	return map[string]any{
		"token": v.Token, "teamName": v.TeamName, "teamImage": orgAvatarURL("team", v.TeamID, v.TeamImage), "teamRef": inviteTeamRef(v),
		"workspaceSlug": v.WorkspaceSlug, "projectKey": v.ProjectKey, "projectName": v.ProjectName,
		"email": v.Email, "teamRole": v.TeamRole, "role": inviteRole(v), "roleId": v.RoleID,
		"roleName": v.RoleName, "status": v.Status, "createdAt": v.CreatedAt,
		"expired": expired, "locked": false,
		"hasAccount": s.Store.UserEmailExists(r.Context(), v.Email),
	}, nil
}

// acceptedInviteMap is where the invitee goes after accepting.
func acceptedInviteMap(v *store.InviteContext) map[string]any {
	return map[string]any{
		"teamName": v.TeamName, "teamRef": inviteTeamRef(v), "workspaceSlug": v.WorkspaceSlug,
		"projectKey": v.ProjectKey, "projectName": v.ProjectName, "role": inviteRole(v),
	}
}

// inviteResultMap is the upstream InviteCreateResult returned by create and
// renew: the manager-facing invite row plus the token and the mail outcome.
func inviteResultMap(v *store.InviteContext, emailQueued, emailFailed bool) map[string]any {
	var respondedAt any
	if v.RespondedAt != nil {
		respondedAt = *v.RespondedAt
	}
	return map[string]any{
		"id": v.ID, "token": v.Token, "email": v.Email, "teamRole": v.TeamRole,
		"projectKey": v.ProjectKey, "projectName": v.ProjectName,
		"role": inviteRole(v), "roleId": v.RoleID, "roleName": v.RoleName,
		"status": v.Status, "createdAt": v.CreatedAt, "expiresAt": v.ExpiresAt,
		"respondedAt": respondedAt, "invitedByName": v.InvitedByName, "invitedByEmail": nil,
		"emailQueued": emailQueued, "emailFailed": emailFailed,
	}
}
