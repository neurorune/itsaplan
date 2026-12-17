package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// This file holds parity helpers owned by Backend Agent A. They are additive and
// only use SQLite-compatible SQL through the store adapter.

// ---------------- sessions ----------------

// DeleteOtherSessions revokes every session of a user except keepID.
func (s *Store) DeleteOtherSessions(ctx context.Context, userID, keepID string) error {
	if keepID == "" {
		_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE user_id=$1`, userID)
		return err
	}
	_, err := s.Pool.Exec(ctx, `DELETE FROM session WHERE user_id=$1 AND id<>$2`, userID, keepID)
	return err
}

// ---------------- preferences ----------------

var preferenceKeyToColumn = map[string]string{
	"timezone":                     "timezone",
	"timeFormat":                   "time_format",
	"time_format":                  "time_format",
	"locale":                       "locale",
	"theme":                        "theme",
	"palette":                      "palette",
	"customTheme":                  "custom_theme",
	"custom_theme":                 "custom_theme",
	"issueOpenMode":                "issue_open_mode",
	"issue_open_mode":              "issue_open_mode",
	"startPage":                    "start_page",
	"start_page":                   "start_page",
	"showChatByDefault":            "show_chat_by_default",
	"show_chat_by_default":         "show_chat_by_default",
	"agentRunsView":                "agent_runs_view",
	"agent_runs_view":              "agent_runs_view",
	"issueStatsOpen":               "issue_stats_open",
	"issue_stats_open":             "issue_stats_open",
	"issueStatsView":               "issue_stats_view",
	"issue_stats_view":             "issue_stats_view",
	"issueActivityView":            "issue_activity_view",
	"issue_activity_view":          "issue_activity_view",
	"documentCommentsSort":         "document_comments_sort",
	"document_comments_sort":       "document_comments_sort",
	"autoWatch":                    "auto_watch",
	"auto_watch":                   "auto_watch",
	"onboardingSeen":               "onboarding_seen",
	"onboarding_seen":              "onboarding_seen",
	"showcaseSeen":                 "showcase_seen",
	"showcase_seen":                "showcase_seen",
	"unsentCommentNoticeHidden":    "unsent_comment_notice_hidden",
	"unsent_comment_notice_hidden": "unsent_comment_notice_hidden",
	"lastProjectId":                "last_project_id",
	"last_project_id":              "last_project_id",
	"lastWorkspaceId":              "last_workspace_id",
	"last_workspace_id":            "last_workspace_id",
	"hotkeys":                      "hotkeys",
}

// PreferenceMap loads a user's preferences as a camelCase map.
func (s *Store) PreferenceMap(ctx context.Context, userID string) (map[string]any, error) {
	out := defaultPreferenceMap()
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT json_object(
		'timezone', timezone,
		'timeFormat', time_format,
		'locale', locale,
		'theme', theme,
		'palette', palette,
		'customTheme', custom_theme,
		'issueOpenMode', issue_open_mode,
		'startPage', start_page,
		'showChatByDefault', show_chat_by_default,
		'agentRunsView', agent_runs_view,
		'issueStatsOpen', issue_stats_open,
		'issueStatsView', issue_stats_view,
		'issueActivityView', issue_activity_view,
		'documentCommentsSort', document_comments_sort,
		'autoWatch', auto_watch,
		'onboardingSeen', onboarding_seen,
		'showcaseSeen', showcase_seen,
		'unsentCommentNoticeHidden', unsent_comment_notice_hidden,
		'lastProjectId', last_project_id,
		'lastWorkspaceId', last_workspace_id,
		'hotkeys', hotkeys,
		'defaultView', start_page
	) FROM user_preference WHERE user_id=$1`, userID).Scan(&raw)
	if err == sql.ErrNoRows {
		return out, nil
	}
	if err != nil {
		return nil, err
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return out, nil
	}
	for k, v := range decoded {
		out[k] = v
	}
	if rawHotkeys, ok := out["hotkeys"].(string); ok && rawHotkeys != "" {
		var hk any
		if json.Unmarshal([]byte(rawHotkeys), &hk) == nil && hk != nil {
			out["hotkeys"] = hk
		} else {
			out["hotkeys"] = map[string]any{}
		}
	}
	if ct, ok := out["customTheme"].(string); ok && ct != "" {
		var v any
		if json.Unmarshal([]byte(ct), &v) == nil {
			out["customTheme"] = v
		}
	}
	return out, nil
}

func defaultPreferenceMap() map[string]any {
	return map[string]any{
		"timezone":                  "UTC",
		"timeFormat":                "24h",
		"locale":                    "en",
		"theme":                     "system",
		"palette":                   "violet",
		"customTheme":               nil,
		"issueOpenMode":             "panel",
		"startPage":                 "home",
		"showChatByDefault":         true,
		"agentRunsView":             "full",
		"issueStatsOpen":            true,
		"issueStatsView":            "compact",
		"issueActivityView":         "flat",
		"documentCommentsSort":      "position",
		"autoWatch":                 true,
		"onboardingSeen":            false,
		"showcaseSeen":              false,
		"unsentCommentNoticeHidden": false,
		"lastProjectId":             nil,
		"lastWorkspaceId":           nil,
		"hotkeys":                   map[string]any{},
	}
}

// UpdatePreferenceMap merges a camelCase/snake_case patch into preferences.
func (s *Store) UpdatePreferenceMap(ctx context.Context, userID string, patch map[string]any) error {
	if _, err := s.Pool.Exec(ctx, `INSERT INTO user_preference(user_id) VALUES($1) ON CONFLICT (user_id) DO NOTHING`, userID); err != nil {
		return err
	}
	for k, v := range patch {
		col, ok := preferenceKeyToColumn[k]
		if !ok {
			continue
		}
		val := v
		if col == "hotkeys" || col == "custom_theme" {
			if v != nil {
				b, _ := json.Marshal(v)
				val = string(b)
			}
		}
		if _, err := s.Pool.Exec(ctx, `UPDATE user_preference SET `+col+`=$2, updated_at=now() WHERE user_id=$1`, userID, val); err != nil {
			return err
		}
	}
	return nil
}

// ---------------- workspaces ----------------

// WorkspaceStanding returns "owner", "admin" or "".
func (s *Store) WorkspaceStanding(ctx context.Context, workspaceID int, userID string) string {
	var role string
	_ = s.Pool.QueryRow(ctx, `SELECT role FROM workspace_manager WHERE workspace_id=$1 AND user_id=$2`,
		workspaceID, userID).Scan(&role)
	return role
}

// WorkspacesForUser lists workspaces the user manages or shares a team with.
func (s *Store) WorkspacesForUser(ctx context.Context, userID string, all bool) ([]map[string]any, error) {
	q := `SELECT w.id,w.name,w.slug,COALESCE(w.previous_slug,''),w.color,COALESCE(w.image,''),
		w.team_creation,w.max_concurrent_runs,w.sharing_enabled,w.sharing_teams_only,w.created_at,
		COALESCE((SELECT m.role FROM workspace_manager m WHERE m.workspace_id=w.id AND m.user_id=$1 LIMIT 1), '')
		FROM workspace w`
	args := []any{userID}
	if !all {
		q += ` WHERE EXISTS (SELECT 1 FROM workspace_manager m WHERE m.workspace_id=w.id AND m.user_id=$1)
			OR EXISTS (SELECT 1 FROM team_member tm JOIN team t ON t.id=tm.team_id
				WHERE t.workspace_id=w.id AND tm.user_id=$1)`
	}
	q += ` ORDER BY w.id`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, maxRuns int
		var name, slug, prev, color, image, teamCreation string
		var shareEnabled, shareTeamsOnly bool
		var created time.Time
		var managerRole string
		if err := rows.Scan(&id, &name, &slug, &prev, &color, &image, &teamCreation, &maxRuns,
			&shareEnabled, &shareTeamsOnly, &created, &managerRole); err != nil {
			return nil, err
		}
		var role any
		if managerRole != "" {
			if managerRole == "owner" {
				role = "owner"
			} else {
				role = "admin"
			}
		}
		canCreate := teamCreation == "everyone" || role == "owner" || (teamCreation == "admins" && role == "admin")
		out = append(out, map[string]any{
			"id": id, "name": name, "slug": slug, "previousSlug": nullIfEmpty(prev),
			"color": color, "image": nullIfEmpty(image), "teamCreation": teamCreation,
			"maxConcurrentRuns": maxRuns, "sharingEnabled": shareEnabled,
			"sharingTeamsOnly": shareTeamsOnly, "inherited": false, "createdAt": created,
			"role": role, "canCreateTeam": canCreate, "locked": false,
		})
	}
	return out, rows.Err()
}

func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// WorkspaceDeleteBlockers counts work that keeps a workspace from being deleted.
func (s *Store) WorkspaceDeleteBlockers(ctx context.Context, workspaceID int) (map[string]int, error) {
	out := map[string]int{}
	var projects, agents int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM project p JOIN team t ON t.id=p.team_id
		WHERE t.workspace_id=$1`, workspaceID).Scan(&projects); err != nil {
		return nil, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_agent a JOIN team t ON t.id=a.team_id
		WHERE t.workspace_id=$1`, workspaceID).Scan(&agents); err != nil {
		return nil, err
	}
	out["projects"] = projects
	out["agents"] = agents
	return out, nil
}

// WorkspaceManagersFull lists managers with user-facing keys.
func (s *Store) WorkspaceManagersFull(ctx context.Context, workspaceID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id,u.name,u.email,u.image,COALESCE(m.role,'owner'),m.answers_join_requests FROM workspace_manager m
		JOIN "user" u ON u.id=m.user_id WHERE m.workspace_id=$1
		ORDER BY CASE WHEN m.role='owner' THEN 0 ELSE 1 END, m.created_at`, workspaceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email string
		var image *string
		var role string
		var answers bool
		if err := rows.Scan(&id, &name, &email, &image, &role, &answers); err != nil {
			return nil, err
		}
		if role != "owner" {
			role = "admin"
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"role": role, "answersJoinRequests": answers,
		})
	}
	return out, rows.Err()
}

// WorkspaceSlugTaken reports whether a workspace or team already uses a slug.
func (s *Store) WorkspaceSlugTaken(ctx context.Context, slug string, exceptWorkspaceID int) bool {
	var n int
	_ = s.Pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM workspace WHERE slug=$1 AND id<>$2)
		+ (SELECT count(*) FROM team WHERE slug=$1 AND workspace_id<>$2)`, slug, exceptWorkspaceID).Scan(&n)
	return n > 0
}

// ---------------- teams ----------------

// TeamHasWork counts projects and agents owned by a team.
func (s *Store) TeamHasWork(ctx context.Context, teamID int) (int, int, error) {
	var projects, agents int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM project WHERE team_id=$1`, teamID).Scan(&projects); err != nil {
		return 0, 0, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_agent WHERE team_id=$1`, teamID).Scan(&agents); err != nil {
		return 0, 0, err
	}
	return projects, agents, nil
}

// TeamDefaultAgentIDs returns the team's default agent ids for new projects.
func (s *Store) TeamDefaultAgentIDs(ctx context.Context, teamID int) ([]int, error) {
	var raw string
	err := s.Pool.QueryRow(ctx, `SELECT COALESCE(default_agent_ids,'[]') FROM team WHERE id=$1`, teamID).Scan(&raw)
	if err != nil {
		return []int{}, err
	}
	var ids []int
	if json.Unmarshal([]byte(raw), &ids) != nil || ids == nil {
		ids = []int{}
	}
	return ids, nil
}

// SetTeamDefaultAgentIDs replaces the team's default agent ids.
func (s *Store) SetTeamDefaultAgentIDs(ctx context.Context, teamID int, ids []int) error {
	if ids == nil {
		ids = []int{}
	}
	_, err := s.Pool.Exec(ctx, `UPDATE team SET default_agent_ids=$2 WHERE id=$1`, teamID, JSON(ids))
	return err
}

// TeamResponseMap builds a team DTO for a viewer.
func (s *Store) TeamResponseMap(ctx context.Context, teamID int, userID string) (map[string]any, error) {
	t, err := s.TeamByID(ctx, teamID)
	if err != nil {
		return nil, err
	}
	ws, err := s.WorkspaceByID(ctx, t.WorkspaceID)
	if err != nil {
		return nil, err
	}
	role := s.TeamRole(ctx, t.ID, userID)
	via := "member"
	if role == "" {
		wsRole := s.WorkspaceStanding(ctx, ws.ID, userID)
		if wsRole != "" {
			via = "workspace"
			role = wsRole
		}
	}
	if role == "" {
		role = "member"
	}
	// Newer upstream ranks: owner/manager/member. Keep old admin mapped too.
	if role == "admin" {
		role = "owner"
	}
	var projects, members, owners, roles, agents, skills, tools int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM project WHERE team_id=$1 AND archived_at IS NULL`, t.ID).Scan(&projects)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_member WHERE team_id=$1`, t.ID).Scan(&members)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_member WHERE team_id=$1 AND role IN ('owner','admin')`, t.ID).Scan(&owners)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_role WHERE team_id=$1`, t.ID).Scan(&roles)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM ai_agent WHERE team_id=$1`, t.ID).Scan(&agents)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_skill WHERE team_id=$1`, t.ID).Scan(&skills)
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM agent_tool WHERE team_id=$1`, t.ID).Scan(&tools)
	source := "direct"
	var joined *time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(source,'direct'),created_at FROM team_member WHERE team_id=$1 AND user_id=$2`,
		t.ID, userID).Scan(&source, &joined)
	if source == "direct" {
		source = "invite"
	}
	var teamCycles bool
	var image, prev *string
	_ = s.Pool.QueryRow(ctx, `SELECT team_cycles,image,previous_slug FROM team WHERE id=$1`, t.ID).Scan(&teamCycles, &image, &prev)
	ref := t.Slug
	if ref == "" {
		ref = strconv.Itoa(t.ID)
	}
	out := map[string]any{
		"id": t.ID, "workspaceId": t.WorkspaceID, "workspaceSlug": ws.Slug,
		"name": t.Name, "slug": nullIfEmpty(t.Slug), "previousSlug": prev, "image": image,
		"ref": ref, "mcpEnabled": t.MCPEnabled, "teamCycles": teamCycles,
		"role": role, "via": via, "source": source, "joinedAt": joined,
		"projectCount": projects, "memberCount": members, "ownerCount": owners,
		"roleCount": roles, "integrationCount": 0, "agentCount": agents,
		"skillCount": skills, "toolCount": tools, "pageCount": 0, "privatePageCount": 0,
		"createdAt": t.CreatedAt,
	}
	return out, nil
}

// TeamMembersPage lists team members with filters and paging.
func (s *Store) TeamMembersPage(ctx context.Context, teamID int, search, kind string, limit, offset int) ([]map[string]any, int, error) {
	from := ` FROM team_member m JOIN "user" u ON u.id=m.user_id
		LEFT JOIN ai_agent a ON a.user_id=u.id WHERE m.team_id=$1`
	args := []any{teamID}
	idx := 2
	if search != "" {
		from += fmt.Sprintf(` AND (u.name ILIKE '%%'||$%d||'%%' OR u.email ILIKE '%%'||$%d||'%%' OR COALESCE(u.username,'') ILIKE '%%'||$%d||'%%' OR COALESCE(a.username,'') ILIKE '%%'||$%d||'%%')`, idx, idx, idx, idx)
		args = append(args, search)
		idx++
	}
	if kind == "agent" {
		from += ` AND u.is_agent=true`
	} else if kind == "human" || kind == "member" {
		from += ` AND u.is_agent=false`
	}
	var total int
	if err := s.Pool.QueryRow(ctx, `SELECT count(*)`+from, args...).Scan(&total); err != nil {
		return nil, 0, err
	}
	if limit <= 0 {
		limit = 50
	}
	q := `SELECT u.id,u.name,u.email,u.image,COALESCE(a.username,u.username),u.is_agent,COALESCE(m.role,'member'),COALESCE(m.source,'direct'),
		COALESCE(m.role_id,0),m.created_at,a.id` + from + fmt.Sprintf(` ORDER BY u.name LIMIT $%d OFFSET $%d`, idx, idx+1)
	args = append(args, limit, offset)
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email, role string
		var image, username *string
		var isAgent bool
		var source string
		var roleID int
		var created time.Time
		var agentID *int
		if err := rows.Scan(&id, &name, &email, &image, &username, &isAgent, &role, &source,
			&roleID, &created, &agentID); err != nil {
			return nil, 0, err
		}
		if role == "admin" {
			role = "owner"
		}
		if isAgent {
			// An agent's standing in a team says nothing about what it may do;
			// the web UI expects the literal 'agent' rank for bot users.
			role = "agent"
		}
		if source == "direct" {
			source = "invite"
		}
		var rid any
		if roleID > 0 {
			rid = roleID
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"username": username, "isAgent": isAgent, "role": role, "source": source,
			"agentId": agentID, "roleId": rid, "joinedAt": created, "createdAt": created,
		})
	}
	return out, total, rows.Err()
}

// SetTeamMemberRoleID updates a team membership rank and optional custom role.
func (s *Store) SetTeamMemberRoleID(ctx context.Context, teamID int, userID, role string, roleID *int) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team_member SET role=$3, role_id=$4 WHERE team_id=$1 AND user_id=$2`,
		teamID, userID, role, roleID)
	if err == nil {
		return nil
	}
	_, err = s.Pool.Exec(ctx, `UPDATE team_member SET role=$3 WHERE team_id=$1 AND user_id=$2`,
		teamID, userID, role)
	return err
}

// TeamAddMemberFull adds a membership with optional role_id.
func (s *Store) TeamAddMemberFull(ctx context.Context, teamID int, userID, role string, roleID *int) error {
	_, err := s.Pool.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role,source,role_id) VALUES($1,$2,$3,'direct',$4)
		ON CONFLICT (team_id,user_id) DO UPDATE SET role=EXCLUDED.role, role_id=EXCLUDED.role_id`,
		teamID, userID, role, roleID)
	return err
}

// TeamCreateWithRole creates a team with a slug and makes the creator owner.
func (s *Store) TeamCreateWithRole(ctx context.Context, t *Team, createdBy string) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO team(workspace_id,name,slug,mcp_enabled,created_at) VALUES($1,$2,$3,$4,now())
			RETURNING id,created_at`, t.WorkspaceID, t.Name, t.Slug, t.MCPEnabled).Scan(&t.ID, &t.CreatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO team_member(team_id,user_id,role,source) VALUES($1,$2,'owner','direct')`, t.ID, createdBy)
		return err
	})
}

// ---------------- project listing / prefs / members ----------------

// ProjectsForUserFull returns projects visible to a user as rich DTO maps.
func (s *Store) ProjectsForUserFull(ctx context.Context, workspaceID int, userID string, all bool) ([]map[string]any, error) {
	q := `SELECT p.id,p.team_id,t.name,COALESCE(t.slug,''),t.workspace_id,w.slug,p.key,p.name,
		p.description,p.icon,p.color,p.next_sequence,p.mcp_enabled,t.mcp_enabled,
		COALESCE(t.team_cycles,false),p.initiatives_enabled,p.dashboards_enabled,p.documents_enabled,
		p.notes_enabled,p.cycles_enabled,p.subtasks_enabled,p.checklists_enabled,p.issue_stats_enabled,
		p.points_estimate_enabled,p.time_estimate_enabled,p.time_logging_enabled,p.require_closed_checklists,
		p.archived_at,p.created_at,
		COALESCE(pm.role,''),COALESCE(pm.is_favorite,false),COALESCE(pm.is_hidden,false),
		(SELECT max(i.updated_at) FROM issue i WHERE i.project_id=p.id)
		FROM project p JOIN team t ON t.id=p.team_id JOIN workspace w ON w.id=t.workspace_id
		LEFT JOIN project_member pm ON pm.project_id=p.id AND pm.user_id=$2
		WHERE t.workspace_id=$1 AND p.archived_at IS NULL`
	args := []any{workspaceID, userID}
	if !all {
		q += ` AND (pm.user_id IS NOT NULL OR EXISTS (SELECT 1 FROM team_member tm WHERE tm.team_id=t.id AND tm.user_id=$2))`
	}
	q += ` ORDER BY p.name`
	rows, err := s.Pool.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, teamID, workspaceIDv, nextSeq int
		var teamName, teamSlug, wsSlug, key, name, description string
		var icon *string
		var color string
		var mcp, teamMcp, teamCycles bool
		var initiatives, dashboards, documents, notes, cycles, subtasks, checklists bool
		var issueStats, pointsEst, timeEst, timeLog, reqClosed bool
		var archivedAt *time.Time
		var createdAt time.Time
		var pmRole string
		var isFav, isHidden bool
		var lastActivityRaw sql.NullString
		if err := rows.Scan(&id, &teamID, &teamName, &teamSlug, &workspaceIDv, &wsSlug, &key, &name,
			&description, &icon, &color, &nextSeq, &mcp, &teamMcp, &teamCycles, &initiatives, &dashboards,
			&documents, &notes, &cycles, &subtasks, &checklists, &issueStats, &pointsEst, &timeEst,
			&timeLog, &reqClosed, &archivedAt, &createdAt, &pmRole, &isFav, &isHidden, &lastActivityRaw); err != nil {
			return nil, err
		}
		var lastActivity *time.Time
		if lastActivityRaw.Valid && lastActivityRaw.String != "" {
			if parsed, perr := parseDBTime(lastActivityRaw.String); perr == nil {
				lastActivity = &parsed
			}
		}
		teamRef := teamSlug
		if teamRef == "" {
			teamRef = strconv.Itoa(teamID)
		}
		role := "member"
		via := "team"
		if pmRole == "admin" || pmRole == "owner" {
			role = "owner"
			via = "member"
		} else if pmRole != "" {
			role = "member"
			via = "member"
		}
		out = append(out, map[string]any{
			"id": id, "teamId": teamID, "teamName": teamName, "teamImage": nil,
			"teamRef": teamRef, "workspaceId": workspaceIDv, "workspaceSlug": wsSlug,
			"key": key, "ref": teamRef + "." + key, "name": name, "description": description,
			"icon": icon, "color": color, "nextSequence": nextSeq,
			"mcpEnabled": mcp, "teamMcpEnabled": teamMcp, "teamCycles": teamCycles,
			"initiativesEnabled": initiatives, "dashboardsEnabled": dashboards,
			"documentsEnabled": documents, "notesEnabled": notes, "cyclesEnabled": cycles,
			"subtasksEnabled": subtasks, "checklistsEnabled": checklists,
			"issueStatsEnabled": issueStats, "pointsEstimateEnabled": pointsEst,
			"timeEstimateEnabled": timeEst, "timeLoggingEnabled": timeLog,
			"requireClosedChecklists": reqClosed, "archivedAt": archivedAt,
			"createdAt": createdAt, "role": role, "via": via, "isFavorite": isFav,
			"isHidden": isHidden, "lastActivityAt": lastActivity,
		})
	}
	return out, rows.Err()
}

// ProjectPreferences reads a user's project_member flags.
func (s *Store) ProjectPreferences(ctx context.Context, projectID int, userID string) (map[string]any, error) {
	var fav, hidden bool
	err := s.Pool.QueryRow(ctx, `SELECT is_favorite,is_hidden FROM project_member WHERE project_id=$1 AND user_id=$2`,
		projectID, userID).Scan(&fav, &hidden)
	if err == sql.ErrNoRows {
		return map[string]any{"isFavorite": false, "isHidden": false}, nil
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"isFavorite": fav, "isHidden": hidden}, nil
}

// SetProjectPreferences updates a user's project flags, creating a membership row if needed.
func (s *Store) SetProjectPreferences(ctx context.Context, projectID int, userID string, isFavorite, isHidden *bool) error {
	if _, err := s.Pool.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source) VALUES($1,$2,'member','direct')
		ON CONFLICT (project_id,user_id) DO NOTHING`, projectID, userID); err != nil {
		return err
	}
	if isFavorite != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE project_member SET is_favorite=$3 WHERE project_id=$1 AND user_id=$2`,
			projectID, userID, *isFavorite); err != nil {
			return err
		}
	}
	if isHidden != nil {
		if _, err := s.Pool.Exec(ctx, `UPDATE project_member SET is_hidden=$3 WHERE project_id=$1 AND user_id=$2`,
			projectID, userID, *isHidden); err != nil {
			return err
		}
	}
	return nil
}

// ProjectMembersFull lists project members with rich fields.
func (s *Store) ProjectMembersFull(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT u.id,u.name,u.email,u.username,u.image,u.is_agent,m.role,COALESCE(m.role_id,0),
		m.description,COALESCE(m.source,'direct'),m.created_at,COALESCE(up.timezone,'UTC'),
		COALESCE(tr.name,'')
		FROM project_member m JOIN "user" u ON u.id=m.user_id
		LEFT JOIN user_preference up ON up.user_id=u.id
		LEFT JOIN team_role tr ON tr.id=m.role_id
		WHERE m.project_id=$1 ORDER BY CASE WHEN m.role IN ('owner','admin') THEN 0 ELSE 1 END, m.created_at`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email, role, description, source, timezone, roleName string
		var username, image *string
		var isAgent bool
		var roleID int
		var created time.Time
		if err := rows.Scan(&id, &name, &email, &username, &image, &isAgent, &role, &roleID,
			&description, &source, &created, &timezone, &roleName); err != nil {
			return nil, err
		}
		if role == "admin" {
			role = "owner"
		}
		if source == "direct" {
			source = "invite"
		}
		var rid any
		if roleID > 0 {
			rid = roleID
		}
		var rname any
		if roleName != "" {
			rname = roleName
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "username": username,
			"image": AvatarImage(id, image), "isAgent": isAgent, "role": role, "roleId": rid,
			"roleName": rname, "description": description, "source": source, "timezone": timezone,
			"joinedAt": created, "createdAt": created,
		})
	}
	return out, rows.Err()
}

// ProjectMemberRoleInfo returns role/source/role_id/description for one member.
func (s *Store) ProjectMemberRoleInfo(ctx context.Context, projectID int, userID string) (string, string, int, string, bool) {
	var role, source, description string
	var roleID int
	err := s.Pool.QueryRow(ctx, `SELECT role,COALESCE(source,'direct'),COALESCE(role_id,0),description
		FROM project_member WHERE project_id=$1 AND user_id=$2`, projectID, userID).
		Scan(&role, &source, &roleID, &description)
	if err != nil {
		return "", "", 0, "", false
	}
	return role, source, roleID, description, true
}

// ProjectCountOwners counts members with the owner/admin role.
func (s *Store) ProjectCountOwners(ctx context.Context, projectID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM project_member WHERE project_id=$1 AND role IN ('owner','admin')`, projectID).Scan(&n)
	return n, err
}

// SetProjectMemberDescription updates a member's description.
func (s *Store) SetProjectMemberDescription(ctx context.Context, projectID int, userID, description string) (bool, error) {
	res, err := s.Pool.Exec(ctx, `UPDATE project_member SET description=$3 WHERE project_id=$1 AND user_id=$2`,
		projectID, userID, description)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// UpsertProjectMemberFull adds/updates a member with optional role id.
func (s *Store) UpsertProjectMemberFull(ctx context.Context, projectID int, userID, role string, roleID *int, description *string) error {
	if _, err := s.Pool.Exec(ctx, `INSERT INTO project_member(project_id,user_id,role,source,role_id,description)
		VALUES($1,$2,$3,'direct',$4,COALESCE($5,'')) ON CONFLICT (project_id,user_id) DO UPDATE SET role=EXCLUDED.role,
		role_id=EXCLUDED.role_id`+func() string {
		if description != nil {
			return `, description=EXCLUDED.description`
		}
		return ""
	}(), projectID, userID, role, NullInt(roleID), NullStr(description)); err != nil {
		return err
	}
	return nil
}

// ---------------- columns ----------------

// ColumnIssueCounts returns active and archived issue counts for a column.
func (s *Store) ColumnIssueCounts(ctx context.Context, columnID int) (int, int, error) {
	var total, archived int
	err := s.Pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE archived_at IS NULL),
		count(*) FILTER (WHERE archived_at IS NOT NULL)
		FROM issue WHERE column_id=$1`, columnID).Scan(&total, &archived)
	return total, archived, err
}

// ColumnWIPCount counts active issues currently in a column.
func (s *Store) ColumnWIPCount(ctx context.Context, columnID int) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue WHERE column_id=$1 AND archived_at IS NULL`, columnID).Scan(&n)
	return n, err
}

// DeleteColumnMove moves all issues of a deleted column to fallback and starts a new status stretch.
func (s *Store) DeleteColumnMove(ctx context.Context, id, fallbackID int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		if _, err := tx.Exec(ctx, `UPDATE issue_status SET left_at=now() WHERE issue_id IN (SELECT id FROM issue WHERE column_id=$1) AND left_at IS NULL`, id); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE issue SET column_id=$2,updated_at=now() WHERE column_id=$1`, id, fallbackID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO issue_status(issue_id,column_id,column_name,state_type,entered_at)
			SELECT i.id,c.id,c.name,c.state_type,now() FROM issue i JOIN project_column c ON c.id=$2 WHERE i.column_id=$2`, id, fallbackID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM project_column WHERE id=$1`, id)
		return err
	})
}

// ---------------- issue field values ----------------

// IssueFieldsFull lists every applicable field for an issue with its value.
func (s *Store) IssueFieldsFull(ctx context.Context, issueID int) ([]map[string]any, error) {
	var projectID, typeID int
	if err := s.Pool.QueryRow(ctx, `SELECT project_id,COALESCE(type_id,0) FROM issue WHERE id=$1`, issueID).Scan(&projectID, &typeID); err != nil {
		return nil, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT f.id,f.name,f.field_type,f.member_scope,
		v.value_text,v.value_number,v.value_bool,v.value_date,v.value_datetime,v.value_datetime_end,
		v.value_user_id,COALESCE(v.option_ids,'[]'),COALESCE(v.user_ids,'[]')
		FROM custom_field f LEFT JOIN issue_field_value v ON v.field_id=f.id AND v.issue_id=$2
		WHERE f.project_id=$1 AND (f.issue_type_id IS NULL OR f.issue_type_id=$3)
		ORDER BY f.position,f.id`, projectID, issueID, typeID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var fieldID int
		var name, fieldType string
		var memberScope *string
		var text, userID, optRaw, usersRaw *string
		var num *float64
		var b *bool
		var d, dt, dtEnd *time.Time
		if err := rows.Scan(&fieldID, &name, &fieldType, &memberScope, &text, &num, &b, &d, &dt, &dtEnd,
			&userID, &optRaw, &usersRaw); err != nil {
			return nil, err
		}
		var value any
		switch {
		case text != nil:
			value = *text
		case num != nil:
			value = *num
		case b != nil:
			value = *b
		case d != nil:
			value = d.Format("2006-01-02")
		case dt != nil:
			value = dt
		case userID != nil:
			value = *userID
		}
		optionIDs := []int{}
		if optRaw != nil {
			_ = json.Unmarshal([]byte(*optRaw), &optionIDs)
		}
		userIDs := []string{}
		if usersRaw != nil {
			_ = json.Unmarshal([]byte(*usersRaw), &userIDs)
		}
		if userID != nil && len(userIDs) == 0 && (fieldType == "member" || fieldType == "multi_member") {
			userIDs = []string{*userID}
		}
		var valueEnd any
		if dtEnd != nil {
			valueEnd = *dtEnd
		}
		out = append(out, map[string]any{
			"fieldId": fieldID, "name": name, "fieldType": fieldType, "memberScope": memberScope,
			"value": value, "valueEnd": valueEnd, "optionIds": optionIDs, "userIds": userIDs,
		})
	}
	return out, rows.Err()
}

// SetIssueFieldValueTyped writes a value for a custom field on an issue.
func (s *Store) SetIssueFieldValueTyped(ctx context.Context, issueID, fieldID int, in map[string]any) error {
	var projectID, issueProjectID int
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM custom_field WHERE id=$1`, fieldID).Scan(&projectID); err != nil {
		return ErrNotFound
	}
	if err := s.Pool.QueryRow(ctx, `SELECT project_id FROM issue WHERE id=$1`, issueID).Scan(&issueProjectID); err != nil {
		return ErrNotFound
	}
	if projectID != issueProjectID {
		return fmt.Errorf("field does not belong to issue project")
	}
	getS := func(k string) any {
		if v, ok := in[k].(string); ok {
			return v
		}
		return nil
	}
	val := in["value"]
	if _, has := in["value"]; !has {
		// Legacy shape: typed keys.
		if v := getS("text"); v != nil {
			val = v
		} else if v, ok := in["number"].(float64); ok {
			val = v
		} else if v, ok := in["bool"].(bool); ok {
			val = v
		} else if v := getS("date"); v != nil {
			val = v
		} else if v := getS("datetime"); v != nil {
			val = v
		} else if v := getS("userId"); v != nil {
			val = v
		}
	}
	var text, dateVal, dtVal, dtEnd, userID any
	var num any
	var b any
	var optionIDs, userIDs any = "[]", "[]"
	if val != nil {
		switch v := val.(type) {
		case string:
			text = v
		case float64:
			num = v
		case int:
			num = float64(v)
		case bool:
			b = v
		default:
			text = fmt.Sprint(v)
		}
	}
	if v, ok := in["valueEnd"].(string); ok && v != "" {
		dtEnd = v
	}
	if arr, ok := in["optionIds"].([]any); ok {
		bytes, _ := json.Marshal(intSliceFromAny(arr))
		optionIDs = string(bytes)
	} else if arr, ok := in["optionIds"].([]int); ok {
		bytes, _ := json.Marshal(arr)
		optionIDs = string(bytes)
	}
	if arr, ok := in["userIds"].([]any); ok {
		bytes, _ := json.Marshal(stringSliceFromAny(arr))
		userIDs = string(bytes)
	} else if arr, ok := in["userIds"].([]string); ok {
		bytes, _ := json.Marshal(arr)
		userIDs = string(bytes)
	}
	if userID == nil {
		if v, ok := in["userId"].(string); ok && v != "" {
			userID = v
		}
	}
	// Clear everything when the value was explicitly set to null.
	if v, has := in["value"]; has && v == nil {
		optionIDs, userIDs = "[]", "[]"
		text, num, b, dateVal, dtVal, dtEnd, userID = nil, nil, nil, nil, nil, nil, nil
	}
	// Map string values into date/datetime columns based on field type.
	var fieldType string
	_ = s.Pool.QueryRow(ctx, `SELECT field_type FROM custom_field WHERE id=$1`, fieldID).Scan(&fieldType)
	if text != nil {
		if ts, ok := text.(string); ok {
			switch fieldType {
			case "date":
				dateVal, text = ts, nil
			case "datetime", "datetime_range":
				dtVal, text = ts, nil
			case "member":
				userID, text = ts, nil
			}
		}
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO issue_field_value(issue_id,field_id,value_text,value_number,value_bool,value_date,value_datetime,value_datetime_end,value_user_id,option_ids,user_ids)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (issue_id,field_id) DO UPDATE SET value_text=EXCLUDED.value_text,value_number=EXCLUDED.value_number,
		value_bool=EXCLUDED.value_bool,value_date=EXCLUDED.value_date,value_datetime=EXCLUDED.value_datetime,
		value_datetime_end=EXCLUDED.value_datetime_end,value_user_id=EXCLUDED.value_user_id,
		option_ids=EXCLUDED.option_ids,user_ids=EXCLUDED.user_ids`,
		issueID, fieldID, text, num, b, dateVal, dtVal, dtEnd, userID, optionIDs, userIDs)
	return err
}

func intSliceFromAny(in []any) []int {
	out := []int{}
	for _, v := range in {
		if f, ok := v.(float64); ok {
			out = append(out, int(f))
		}
	}
	return out
}

func stringSliceFromAny(in []any) []string {
	out := []string{}
	for _, v := range in {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// ---------------- issue relations / refs ----------------

// IssueStatusSince returns when the issue entered its current column.
func (s *Store) IssueStatusSince(ctx context.Context, issueID int) time.Time {
	var entered time.Time
	err := s.Pool.QueryRow(ctx, `SELECT entered_at FROM issue_status WHERE issue_id=$1 AND left_at IS NULL ORDER BY id DESC LIMIT 1`, issueID).Scan(&entered)
	if err == nil {
		return entered
	}
	var created time.Time
	_ = s.Pool.QueryRow(ctx, `SELECT created_at FROM issue WHERE id=$1`, issueID).Scan(&created)
	return created
}

// IssueLoggedMinutes sums logged time entries for an issue.
func (s *Store) IssueLoggedMinutes(ctx context.Context, issueID int) int {
	var total int
	_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(minutes),0) FROM issue_worklog WHERE issue_id=$1`, issueID).Scan(&total)
	return total
}

// IssueAncestorIDs climbs parent links and returns ancestors from parent upward.
func (s *Store) IssueAncestorIDs(ctx context.Context, issueID int) []int {
	var out []int
	cur := issueID
	seen := map[int]bool{issueID: true}
	for i := 0; i < 16; i++ {
		var parent *int
		if err := s.Pool.QueryRow(ctx, `SELECT parent_id FROM issue WHERE id=$1`, cur).Scan(&parent); err != nil || parent == nil {
			break
		}
		if seen[*parent] {
			break
		}
		seen[*parent] = true
		out = append(out, *parent)
		cur = *parent
	}
	return out
}

// IssueAncestors returns ancestor issue ids from top level down to the parent.
func (s *Store) IssueAncestors(ctx context.Context, issueID int) []int {
	up := s.IssueAncestorIDs(ctx, issueID)
	out := make([]int, len(up))
	for i := range up {
		out[i] = up[len(up)-1-i]
	}
	return out
}

// IssueRefMap returns the compact issue reference map.
func (s *Store) IssueRefMap(ctx context.Context, issueID int) map[string]any {
	x, err := s.IssueByID(ctx, issueID)
	if err != nil {
		return nil
	}
	return map[string]any{
		"id": x.ID, "sequenceNumber": x.SequenceNumber, "identifier": x.Key,
		"key": x.Key, "title": x.Title, "columnId": x.ColumnID, "typeId": x.TypeID,
		"assigneeUserId": x.AssigneeUserID, "assigneeName": x.AssigneeName,
		"archived": x.ArchivedAt != nil, "source": nil, "projectId": x.ProjectID, "parentId": x.ParentID,
	}
}

// IssueLinksRich lists linked issues in the upstream shape with extras.
func (s *Store) IssueLinksRich(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `
		SELECT l.id,l.kind,l.source_issue_id,l.target_issue_id,
		       CASE WHEN l.source_issue_id=$1 THEN 'outward' ELSE 'inward' END,
		       x.id,x.sequence_number,x.title,p.key,x.column_id,x.type_id,x.assignee_user_id,
		       x.archived_at,u.name,x.parent_id,x.project_id
		FROM issue_link l
		JOIN issue x ON x.id = CASE WHEN l.source_issue_id=$1 THEN l.target_issue_id ELSE l.source_issue_id END
		JOIN project p ON p.id=x.project_id
		LEFT JOIN "user" u ON u.id=x.assignee_user_id
		WHERE l.source_issue_id=$1 OR l.target_issue_id=$1
		ORDER BY l.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, src, tgt, xid, seq, colID, projID int
		var kind, dir, title, key string
		var typeID, parentID *int
		var assignee, name *string
		var archivedAt *time.Time
		if err := rows.Scan(&id, &kind, &src, &tgt, &dir, &xid, &seq, &title, &key, &colID,
			&typeID, &assignee, &archivedAt, &name, &parentID, &projID); err != nil {
			return nil, err
		}
		issue := map[string]any{
			"id": xid, "sequenceNumber": seq, "identifier": key + "-" + strconv.Itoa(seq),
			"key": key + "-" + strconv.Itoa(seq), "title": title, "columnId": colID,
			"typeId": typeID, "assigneeUserId": assignee, "assigneeName": name,
			"archived": archivedAt != nil, "source": nil, "projectId": projID, "parentId": parentID,
		}
		out = append(out, map[string]any{
			"id": id, "kind": kind, "direction": dir, "issue": issue,
			"issueId": xid, "title": title, "key": issue["key"], "url": nil,
		})
	}
	return out, rows.Err()
}

// IssueLinkExists checks for an existing link in either direction.
func (s *Store) IssueLinkExists(ctx context.Context, a, b int, kind string) (int, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue_link WHERE kind=$3 AND
		((source_issue_id=$1 AND target_issue_id=$2) OR (source_issue_id=$2 AND target_issue_id=$1))`,
		a, b, kind).Scan(&n)
	return n, err
}

// DeleteIssueLink removes a link if it belongs to issueID.
func (s *Store) DeleteIssueLink(ctx context.Context, issueID, linkID int) (bool, error) {
	res, err := s.Pool.Exec(ctx, `DELETE FROM issue_link WHERE id=$1 AND (source_issue_id=$2 OR target_issue_id=$2)`, linkID, issueID)
	if err != nil {
		return false, err
	}
	return res.RowsAffected() > 0, nil
}

// ---------------- reactions / watchers ----------------

// ReactionsRich returns reactions grouped by comment id with user lists.
func (s *Store) ReactionsRich(ctx context.Context, issueID int, viewer string) (map[int][]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT r.activity_id, r.emoji, u.id, u.name, r.created_at,
		EXISTS(SELECT 1 FROM issue_activity_reaction x WHERE x.activity_id=r.activity_id AND x.emoji=r.emoji AND x.user_id=$2)
		FROM issue_activity_reaction r JOIN issue_activity a ON a.id=r.activity_id
		JOIN "user" u ON u.id=r.user_id
		WHERE a.issue_id=$1 ORDER BY r.created_at, r.activity_id, r.emoji, u.name`, issueID, viewer)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	type group struct {
		emoji string
		users []map[string]any
		react bool
		order int
	}
	tmp := map[int]map[string]*group{}
	order := 0
	for rows.Next() {
		var aid int
		var emoji, uid, uname string
		var created time.Time
		var reacted bool
		if err := rows.Scan(&aid, &emoji, &uid, &uname, &created, &reacted); err != nil {
			return nil, err
		}
		if tmp[aid] == nil {
			tmp[aid] = map[string]*group{}
		}
		g := tmp[aid][emoji]
		if g == nil {
			g = &group{emoji: emoji, order: order}
			order++
			tmp[aid][emoji] = g
		}
		g.users = append(g.users, map[string]any{"id": uid, "name": uname})
		if reacted {
			g.react = true
		}
	}
	out := map[int][]map[string]any{}
	for aid, groups := range tmp {
		list := make([]map[string]any, 0, len(groups))
		seenOrder := []string{}
		for emoji := range groups {
			seenOrder = append(seenOrder, emoji)
		}
		// stable order by first appearance
		for i := 0; i < len(seenOrder); i++ {
			for j := i + 1; j < len(seenOrder); j++ {
				if groups[seenOrder[j]].order < groups[seenOrder[i]].order {
					seenOrder[i], seenOrder[j] = seenOrder[j], seenOrder[i]
				}
			}
		}
		for _, emoji := range seenOrder {
			g := groups[emoji]
			list = append(list, map[string]any{
				"emoji": g.emoji, "users": g.users, "count": len(g.users), "reacted": g.react,
			})
		}
		out[aid] = list
	}
	return out, rows.Err()
}

// WatchersMap lists watchers with both userId and user fields.
func (s *Store) WatchersMap(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT u.id,u.name,u.email,u.image,u.username,u.is_agent,w.created_at
		FROM issue_watcher w JOIN "user" u ON u.id=w.user_id
		WHERE w.issue_id=$1 AND w.subscribed ORDER BY u.name`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, email string
		var image, username *string
		var isAgent bool
		var created time.Time
		if err := rows.Scan(&id, &name, &email, &image, &username, &isAgent, &created); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{
			"userId": id, "id": id, "name": name, "email": email, "image": AvatarImage(id, image),
			"username": username, "isAgent": isAgent, "joinedAt": created,
		})
	}
	return out, rows.Err()
}

// IssueCommentsCount etc.
// ---------------- cycle history ----------------

// IssueCycleHistoryFull returns cycle stretches with dates and status, dropping
// stretches left before the cycle finished.
func (s *Store) IssueCycleHistoryFull(ctx context.Context, issueID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT ic.cycle_id,c.name,c.start_date,c.end_date,c.completed_at,ic.entered_at,ic.left_at
		FROM issue_cycle ic JOIN cycle c ON c.id=ic.cycle_id
		WHERE ic.issue_id=$1 ORDER BY ic.entered_at,ic.id`, issueID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byCycle := map[int]map[string]any{}
	order := []int{}
	for rows.Next() {
		var id int
		var name string
		var start, end, entered time.Time
		var completedAt, left *time.Time
		if err := rows.Scan(&id, &name, &start, &end, &completedAt, &entered, &left); err != nil {
			return nil, err
		}
		status := cycleStatus(start, end, completedAt)
		keep := left == nil || completedAt != nil || !left.Before(end)
		if !keep {
			// If it was re-entered later the later row will be kept.
			continue
		}
		entry := map[string]any{
			"cycleId": id, "name": name, "startDate": start, "endDate": end,
			"status": status, "enteredAt": entered, "leftAt": left,
		}
		if _, ok := byCycle[id]; !ok {
			order = append(order, id)
		}
		byCycle[id] = entry
	}
	out := []map[string]any{}
	for _, id := range order {
		out = append(out, byCycle[id])
	}
	return out, rows.Err()
}

func cycleStatus(start, end time.Time, completedAt *time.Time) string {
	if completedAt != nil {
		return "completed"
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	s := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	e := time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	if today.Before(s) {
		return "upcoming"
	}
	if today.After(e) {
		return "completed"
	}
	return "active"
}

// CycleProgress counts active/finished issues for a cycle.
func (s *Store) CycleProgress(ctx context.Context, cycleID int) (total, completed, canceled int, err error) {
	err = s.Pool.QueryRow(ctx, `SELECT
		count(*) FILTER (WHERE i.archived_at IS NULL OR pc.state_type='completed'),
		count(*) FILTER (WHERE pc.state_type='completed'),
		count(*) FILTER (WHERE pc.state_type='canceled')
		FROM issue i JOIN project_column pc ON pc.id=i.column_id WHERE i.cycle_id=$1`, cycleID).
		Scan(&total, &completed, &canceled)
	return
}

// CycleOverlaps checks whether another cycle of the same project overlaps dates.
func (s *Store) CycleOverlaps(ctx context.Context, projectID, exceptCycleID int, start, end time.Time) (bool, error) {
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM cycle WHERE project_id=$1 AND id<>$2
		AND date(start_date) <= date($4) AND date(end_date) >= date($3)`,
		projectID, exceptCycleID, start.Format("2006-01-02"), end.Format("2006-01-02")).Scan(&n)
	return n > 0, err
}

// ---------------- project templates ----------------

// UpdateProjectTemplateRow updates name/description/snapshot of a template.
func (s *Store) UpdateProjectTemplateRow(ctx context.Context, id int, name, description string, snapshot any, allTeams bool) error {
	sets := []string{}
	args := []any{id}
	if name != "" {
		args = append(args, name)
		sets = append(sets, fmt.Sprintf("name=$%d", len(args)))
	}
	if description != "" {
		args = append(args, description)
		sets = append(sets, fmt.Sprintf("description=$%d", len(args)))
	}
	if snapshot != nil {
		args = append(args, JSON(snapshot))
		sets = append(sets, fmt.Sprintf("snapshot=$%d", len(args)))
	}
	args = append(args, allTeams)
	sets = append(sets, fmt.Sprintf("all_teams=$%d", len(args)))
	if len(sets) == 0 {
		return nil
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_template SET `+strings.Join(sets, ",")+` WHERE id=$1`, args...)
	return err
}

// SetProjectTemplatePublication sets or clears a template's public link.
func (s *Store) SetProjectTemplatePublication(ctx context.Context, id int, pubID, url *string) error {
	if pubID == nil {
		_, err := s.Pool.Exec(ctx, `UPDATE project_template SET publication_id=NULL,publication_url=NULL,published_at=NULL WHERE id=$1`, id)
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE project_template SET publication_id=$2,publication_url=$3,published_at=now() WHERE id=$1`, id, *pubID, *url)
	return err
}

// ProjectTemplateByPublication loads a published template.
func (s *Store) ProjectTemplateByPublication(ctx context.Context, pubID string) (map[string]any, error) {
	var id int
	var name, description string
	var snapshot []byte
	var allTeams bool
	var pubURL *string
	err := s.Pool.QueryRow(ctx, `SELECT id,name,description,snapshot,all_teams,publication_url
		FROM project_template WHERE publication_id=$1`, pubID).Scan(&id, &name, &description, &snapshot, &allTeams, &pubURL)
	if err != nil {
		return nil, err
	}
	var snap any
	_ = DecodeJSON(snapshot, &snap)
	return map[string]any{"id": id, "name": name, "description": description, "snapshot": snap,
		"allTeams": allTeams, "publicationUrl": pubURL}, nil
}

// BuildProjectSnapshot captures a project's configuration for templates and copies.
func (s *Store) BuildProjectSnapshot(ctx context.Context, projectID int) (map[string]any, error) {
	p, err := s.ProjectByID(ctx, projectID)
	if err != nil {
		return nil, err
	}
	cols, _ := s.Columns(ctx, projectID)
	types, _ := s.IssueTypes(ctx, projectID)
	labels, _ := s.Labels(ctx, projectID)
	groups, _ := s.LabelGroups(ctx, projectID)
	fields, _ := s.CustomFields(ctx, projectID)
	templates, _ := s.IssueTemplatesFull(ctx, projectID)
	views, _ := s.Views(ctx, projectID, "")
	dashboards, _ := s.Dashboards(ctx, projectID)
	actions, _ := s.IssueActionsRich(ctx, projectID)
	return map[string]any{
		"project": map[string]any{
			"name": p.Name, "description": p.Description, "color": p.Color, "icon": p.Icon,
			"mcpEnabled": p.MCPEnabled, "initiativesEnabled": p.InitiativesEnabled,
			"dashboardsEnabled": p.DashboardsEnabled, "documentsEnabled": p.DocumentsEnabled,
			"notesEnabled": p.NotesEnabled, "cyclesEnabled": p.CyclesEnabled,
			"subtasksEnabled": p.SubtasksEnabled, "checklistsEnabled": p.ChecklistsEnabled,
			"issueStatsEnabled": p.IssueStatsEnabled, "pointsEstimateEnabled": p.PointsEstimateEnabled,
			"timeEstimateEnabled": p.TimeEstimateEnabled, "timeLoggingEnabled": p.TimeLoggingEnabled,
			"requireClosedChecklists": p.RequireClosedChecklists,
		},
		"columns": cols, "issueTypes": types, "labels": labels, "labelGroups": groups,
		"customFields": fields, "issueTemplates": templates, "views": views,
		"dashboards": dashboards, "actions": actions,
	}, nil
}

// ---------------- issue templates (rich) ----------------

func scanIssueTemplateRow(row Scanner) (map[string]any, error) {
	var id, projectID int
	var name, description, titleTpl, descTpl string
	var typeID, columnID *int
	var priority, assignee *string
	var labelRaw string
	var created time.Time
	var data []byte
	if err := row.Scan(&id, &projectID, &name, &description, &titleTpl, &descTpl, &typeID,
		&columnID, &priority, &assignee, &labelRaw, &data, &created); err != nil {
		return nil, err
	}
	var labelIDs []int
	if json.Unmarshal([]byte(labelRaw), &labelIDs) != nil || labelIDs == nil {
		labelIDs = []int{}
	}
	var dataMap map[string]any
	_ = DecodeJSON(data, &dataMap)
	if dataMap == nil {
		dataMap = map[string]any{}
	}
	if titleTpl == "" {
		if v, ok := dataMap["title"].(string); ok {
			titleTpl = v
		}
	}
	if descTpl == "" {
		if v, ok := dataMap["description"].(string); ok {
			descTpl = v
		}
	}
	return map[string]any{
		"id": id, "projectId": projectID, "name": name, "description": description,
		"titleTemplate": titleTpl, "descriptionTemplate": descTpl, "typeId": typeID,
		"columnId": columnID, "priority": priority, "assigneeUserId": assignee,
		"labelIds": labelIDs, "data": dataMap, "createdAt": created,
	}, nil
}

// IssueTemplatesFull lists rich issue templates.
func (s *Store) IssueTemplatesFull(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,description,title_template,description_template,
		type_id,column_id,priority,assignee_user_id,label_ids,data,created_at
		FROM issue_template WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		t, err := scanIssueTemplateRow(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// IssueTemplateFull loads a single rich template.
func (s *Store) IssueTemplateFull(ctx context.Context, projectID, id int) (map[string]any, error) {
	row := s.Pool.QueryRow(ctx, `SELECT id,project_id,name,description,title_template,description_template,
		type_id,column_id,priority,assignee_user_id,label_ids,data,created_at
		FROM issue_template WHERE project_id=$1 AND id=$2`, projectID, id)
	return scanIssueTemplateRow(row)
}

// CreateIssueTemplateFull inserts a rich issue template.
func (s *Store) CreateIssueTemplateFull(ctx context.Context, projectID int, in map[string]any) (int, error) {
	var id int
	labelIDs := []int{}
	if arr, ok := in["labelIds"].([]any); ok {
		labelIDs = intSliceFromAny(arr)
	} else if arr, ok := in["labelIds"].([]int); ok {
		labelIDs = arr
	}
	data := in["data"]
	if data == nil {
		data = map[string]any{"title": strVal(in["titleTemplate"]), "description": strVal(in["descriptionTemplate"])}
	}
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_template(project_id,name,description,title_template,description_template,
		type_id,column_id,priority,assignee_user_id,label_ids,data)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11) RETURNING id`,
		projectID, strVal(in["name"]), strVal(in["description"]), strVal(in["titleTemplate"]),
		strVal(in["descriptionTemplate"]), ptrIntFromAny(in["typeId"]), ptrIntFromAny(in["columnId"]),
		ptrStrFromAny(in["priority"]), ptrStrFromAny(in["assigneeUserId"]), JSON(labelIDs), JSON(data)).Scan(&id)
	return id, err
}

// UpdateIssueTemplateFull updates provided fields of a rich template.
func (s *Store) UpdateIssueTemplateFull(ctx context.Context, projectID, id int, in map[string]any) error {
	cur, err := s.IssueTemplateFull(ctx, projectID, id)
	if err != nil {
		return ErrNotFound
	}
	name := strVal(cur["name"])
	if v, ok := in["name"].(string); ok && v != "" {
		name = v
	}
	description := strVal(cur["description"])
	if v, ok := in["description"].(string); ok {
		description = v
	}
	titleTpl := strVal(cur["titleTemplate"])
	if v, ok := in["titleTemplate"].(string); ok {
		titleTpl = v
	}
	descTpl := strVal(cur["descriptionTemplate"])
	if v, ok := in["descriptionTemplate"].(string); ok {
		descTpl = v
	}
	typeID := any(nil)
	if v := cur["typeId"]; v != nil {
		typeID = v
	}
	if v, ok := in["typeId"]; ok {
		typeID = v
	}
	columnID := any(nil)
	if v := cur["columnId"]; v != nil {
		columnID = v
	}
	if v, ok := in["columnId"]; ok {
		columnID = v
	}
	priority := cur["priority"]
	if v, ok := in["priority"]; ok {
		priority = v
	}
	assignee := cur["assigneeUserId"]
	if v, ok := in["assigneeUserId"]; ok {
		assignee = v
	}
	labelIDs := cur["labelIds"]
	if v, ok := in["labelIds"]; ok {
		labelIDs = v
	}
	data := cur["data"]
	if v, ok := in["data"]; ok {
		data = v
	}
	_, err = s.Pool.Exec(ctx, `UPDATE issue_template SET name=$3,description=$4,title_template=$5,
		description_template=$6,type_id=$7,column_id=$8,priority=$9,assignee_user_id=$10,label_ids=$11,data=$12
		WHERE project_id=$1 AND id=$2`, projectID, id, name, description, titleTpl, descTpl,
		typeID, columnID, priority, assignee, JSON(labelIDs), JSON(data))
	return err
}

func strVal(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func ptrIntFromAny(v any) any {
	switch n := v.(type) {
	case float64:
		if n > 0 {
			return int(n)
		}
	case int:
		if n > 0 {
			return n
		}
	}
	return nil
}

func ptrStrFromAny(v any) any {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return nil
}

// ---------------- issue actions (rich) ----------------

// IssueActionsRich lists saved actions with condition/effect/extensions/position.
func (s *Store) IssueActionsRich(ctx context.Context, projectID int) ([]map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,project_id,name,icon,patch,condition,effect,extensions,position,created_at
		FROM issue_saved_action WHERE project_id=$1 ORDER BY position,id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, projectIDv int
		var name, patchRaw, condRaw, effectRaw, extRaw string
		var icon *string
		var position float64
		var created time.Time
		if err := rows.Scan(&id, &projectIDv, &name, &icon, &patchRaw, &condRaw, &effectRaw, &extRaw, &position, &created); err != nil {
			return nil, err
		}
		patch := map[string]any{}
		_ = json.Unmarshal([]byte(patchRaw), &patch)
		cond := map[string]any{}
		_ = json.Unmarshal([]byte(condRaw), &cond)
		effect := map[string]any{}
		_ = json.Unmarshal([]byte(effectRaw), &effect)
		ext := map[string]any{}
		_ = json.Unmarshal([]byte(extRaw), &ext)
		if len(effect) == 0 {
			effect = patch
		}
		iconStr := ""
		if icon != nil {
			iconStr = *icon
		}
		out = append(out, map[string]any{
			"id": id, "projectId": projectIDv, "name": name, "icon": iconStr,
			"condition": cond, "effect": effect, "patch": patch, "extensions": ext,
			"position": position, "createdAt": created,
		})
	}
	return out, rows.Err()
}

// IssueActionByID loads one rich action scoped to project (projectID 0 for any).
func (s *Store) IssueActionByID(ctx context.Context, id, projectID int) (map[string]any, error) {
	projID, err := s.IssueActionProjectID(ctx, id)
	if err != nil {
		return nil, err
	}
	if projectID != 0 && projID != projectID {
		return nil, ErrNotFound
	}
	list, err := s.IssueActionsRich(ctx, projID)
	if err != nil {
		return nil, err
	}
	for _, a := range list {
		if a["id"] == id {
			return a, nil
		}
	}
	return nil, ErrNotFound
}

// CreateIssueActionRich inserts an action with condition/effect/extensions.
func (s *Store) CreateIssueActionRich(ctx context.Context, projectID int, name string, icon *string, condition, effect, extensions any) (int, error) {
	if condition == nil {
		condition = map[string]any{}
	}
	if effect == nil {
		effect = map[string]any{}
	}
	if extensions == nil {
		extensions = map[string]any{}
	}
	var id int
	err := s.Pool.QueryRow(ctx, `INSERT INTO issue_saved_action(project_id,name,icon,patch,condition,effect,extensions,position)
		VALUES($1,$2,$3,$4,$5,$6,$7,COALESCE((SELECT max(position)+1 FROM issue_saved_action WHERE project_id=$1),0))
		RETURNING id`, projectID, name, icon, JSON(effect), JSON(condition), JSON(effect), JSON(extensions)).Scan(&id)
	return id, err
}

// UpdateIssueActionRich edits a rich action.
func (s *Store) UpdateIssueActionRich(ctx context.Context, id, projectID int, in map[string]any) error {
	cur, err := s.IssueActionByID(ctx, id, projectID)
	if err != nil {
		return err
	}
	name := strVal(cur["name"])
	if v, ok := in["name"].(string); ok && v != "" {
		name = v
	}
	icon := cur["icon"]
	if v, ok := in["icon"]; ok {
		icon = v
	}
	condition := cur["condition"]
	if v, ok := in["condition"]; ok {
		condition = v
	}
	effect := cur["effect"]
	if v, ok := in["effect"]; ok {
		effect = v
	}
	if v, ok := in["patch"]; ok {
		effect = v
	}
	extensions := cur["extensions"]
	if v, ok := in["extensions"]; ok {
		extensions = v
	}
	position := cur["position"]
	if v, ok := in["position"].(float64); ok {
		position = v
	}
	_, err = s.Pool.Exec(ctx, `UPDATE issue_saved_action SET name=$3,icon=$4,patch=$5,condition=$6,effect=$7,
		extensions=$8,position=$9,updated_at=now() WHERE id=$1 AND project_id=$2`,
		id, projectID, name, icon, JSON(effect), JSON(condition), JSON(effect), JSON(extensions), position)
	return err
}

// ReorderIssueActions writes positions.
func (s *Store) ReorderIssueActions(ctx context.Context, projectID int, ids []int) error {
	return s.Tx(ctx, func(tx dbTx) error {
		for i, id := range ids {
			if _, err := tx.Exec(ctx, `UPDATE issue_saved_action SET position=$3 WHERE id=$1 AND project_id=$2`, id, projectID, i); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---------------- views ----------------

// ViewResponseMap enriches a view with the caller's favorite/hidden flags.
func (s *Store) ViewResponseMap(ctx context.Context, v *View, userID string) map[string]any {
	favorite, hidden := false, false
	if userID != "" {
		_ = s.Pool.QueryRow(ctx, `SELECT COALESCE(is_favorite,false),COALESCE(is_hidden,false)
			FROM project_view_preference WHERE view_id=$1 AND user_id=$2`, v.ID, userID).Scan(&favorite, &hidden)
	}
	return map[string]any{
		"id": v.ID, "projectId": v.ProjectID, "name": v.Name, "icon": v.Icon,
		"filters": v.Filters, "display": v.Display, "position": v.Position,
		"isPrivate": v.IsPrivate, "ownerUserId": v.OwnerUserID, "shareToken": v.ShareToken,
		"favorite": favorite, "hidden": hidden, "createdAt": v.CreatedAt,
	}
}

// ---------------- invites ----------------

// InviteExpanded loads an invite with team/workspace/project details by token.
func (s *Store) InviteExpandedByToken(ctx context.Context, token string) (map[string]any, error) {
	rows, err := s.Pool.Query(ctx, `SELECT i.id,i.token::text,i.team_id,i.project_id,i.email,i.team_role,i.project_role,
		i.status,i.invited_by_user_id,i.created_at,i.responded_at,i.expires_at,t.name,p.name,w.name,w.slug,u.name
		FROM team_invite i JOIN team t ON t.id=i.team_id JOIN workspace w ON w.id=t.workspace_id
		LEFT JOIN project p ON p.id=i.project_id LEFT JOIN "user" u ON u.id=i.invited_by_user_id
		WHERE i.token::text=$1`, token)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		return nil, ErrNotFound
	}
	var id, teamID int
	var tok, email, teamRole, status string
	var projectID *int
	var projectRole, invitedBy, projectName, inviterName *string
	var expiresAt, responseAt *time.Time
	var createdAt time.Time
	var teamName, wsName, wsSlug string
	if err := rows.Scan(&id, &tok, &teamID, &projectID, &email, &teamRole, &projectRole,
		&status, &invitedBy, &createdAt, &responseAt, &expiresAt, &teamName, &projectName,
		&wsName, &wsSlug, &inviterName); err != nil {
		return nil, err
	}
	expired := expiresAt != nil && expiresAt.Before(time.Now())
	return map[string]any{
		"id": id, "token": tok, "teamId": teamID, "projectId": projectID, "email": email,
		"teamRole": teamRole, "role": teamRole, "projectRole": projectRole, "status": status,
		"invitedByUserId": invitedBy, "createdAt": createdAt, "respondedAt": responseAt,
		"expiresAt": expiresAt, "teamName": teamName, "workspaceName": wsName,
		"projectName": projectName, "workspace": wsSlug, "inviterName": inviterName,
		"expired": expired,
	}, nil
}

// InviteRawByToken returns Invite row by token (string).
func (s *Store) InviteRawByToken(ctx context.Context, token string) (*Invite, error) {
	return s.InviteByToken(ctx, token)
}

// RenewInvite rotates token and resets expiry.
func (s *Store) RenewInvite(ctx context.Context, id int, token string, expires time.Time) (*Invite, error) {
	row := s.Pool.QueryRow(ctx, `UPDATE team_invite SET token=$2,status='pending',created_at=now(),
		responded_at=NULL,accepted_by_user_id=NULL,expires_at=$3 WHERE id=$1 AND status<>'accepted'
		RETURNING `+inviteColsReturning, id, token, expires)
	v, err := scanInvite(row)
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// ExpireInviteExpiry sets expires_at on an invite.
func (s *Store) SetInviteExpiry(ctx context.Context, id int, expires time.Time) error {
	_, err := s.Pool.Exec(ctx, `UPDATE team_invite SET expires_at=$2 WHERE id=$1`, id, expires)
	return err
}

// ---------------- misc user helpers ----------------

// UserHasEmail returns a user id matching an email when present.
func (s *Store) UserEmailExists(ctx context.Context, email string) bool {
	var n int
	_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM "user" WHERE lower(email)=lower($1)`, email).Scan(&n)
	return n > 0
}

// IssueFavoriteReorder validates and stores order (wrapper using existing ReorderFavorites).
// (already present in attachments.go)

// HomeCountsUpstream computes parity home counts.
func (s *Store) HomeCountsUpstream(ctx context.Context, userID string, projectIDs []int, dueTo, cycleEndFrom, cycleEndTo string) (map[string]any, error) {
	out := map[string]any{"forYou": 0, "myIssues": 0, "invites": 0}
	if len(projectIDs) > 0 {
		var myIssues int
		if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM issue i JOIN project_column pc ON pc.id=i.column_id
			WHERE i.project_id=ANY($1) AND i.archived_at IS NULL AND i.assignee_user_id=$2
			AND pc.state_type NOT IN ('completed','canceled')`, projectIDs, userID).Scan(&myIssues); err != nil {
			return nil, err
		}
		out["myIssues"] = myIssues
		var forYou int
		q := `SELECT count(DISTINCT i.id) FROM issue i JOIN project_column pc ON pc.id=i.column_id
			LEFT JOIN cycle c ON c.id=i.cycle_id
			WHERE i.project_id=ANY($1) AND i.archived_at IS NULL AND pc.state_type NOT IN ('completed','canceled')
			AND i.assignee_user_id=$2 AND (`
		conds := []string{"1=0"}
		args := []any{projectIDs, userID}
		if dueTo != "" {
			args = append(args, dueTo)
			conds = append(conds, fmt.Sprintf("date(i.due_date) <= date($%d)", len(args)))
		}
		if cycleEndFrom != "" && cycleEndTo != "" {
			args = append(args, cycleEndFrom, cycleEndTo)
			conds = append(conds, fmt.Sprintf("(c.id IS NOT NULL AND c.completed_at IS NULL AND date(c.end_date) >= date($%d) AND date(c.end_date) <= date($%d))", len(args)-1, len(args)))
		}
		q += strings.Join(conds, " OR ") + ")"
		if err := s.Pool.QueryRow(ctx, q, args...).Scan(&forYou); err != nil {
			return nil, err
		}
		out["forYou"] = forYou
	}
	// Pending invitations for the user's verified email.
	var email string
	var verified bool
	_ = s.Pool.QueryRow(ctx, `SELECT email,email_verified FROM "user" WHERE id=$1`, userID).Scan(&email, &verified)
	if verified && email != "" {
		var invites int
		_ = s.Pool.QueryRow(ctx, `SELECT count(*) FROM team_invite WHERE lower(email)=lower($1) AND status='pending'`, email).Scan(&invites)
		out["invites"] = invites
	}
	return out, nil
}

// Ensure sql import used.
var _ = sql.ErrNoRows
