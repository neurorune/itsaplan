package store

import (
	"context"
	"time"
)

// ---------------- notification inbox ----------------

// NotificationQuery describes the inbox scope and filters used by the
// upstream notifications endpoints.
type NotificationQuery struct {
	CursorTs       *time.Time
	CursorID       int
	Limit          int
	Types          []string
	FromUserID     string
	ProjectID      *int
	ProjectIDs     []int
	TeamIDs        []int
	WorkspaceID    *int
	IncludeRead    bool
	IncludeSnoozed bool
	UnreadOnly     bool
}

const notificationFrom = ` FROM notification n
	LEFT JOIN "user" act ON act.id=n.actor_user_id
	LEFT JOIN issue i ON i.id=n.issue_id
	LEFT JOIN project_column c ON c.id=i.column_id
	LEFT JOIN project_document d ON d.id=n.document_id
	LEFT JOIN project p ON p.id=COALESCE(n.project_id,d.project_id)
	LEFT JOIN team t ON t.id=p.team_id
	LEFT JOIN team dt ON dt.id=d.team_id`

func notificationWhere(userID string, q NotificationQuery) (string, []any) {
	args := []any{userID}
	where := `n.user_id=$1`
	add := func(v any) string {
		args = append(args, v)
		return "$" + itoa(len(args))
	}
	if q.UnreadOnly {
		where += ` AND n.read_at IS NULL`
	} else if !q.IncludeRead {
		where += ` AND n.read_at IS NULL`
	}
	if !q.IncludeSnoozed && !q.UnreadOnly {
		where += ` AND (n.snoozed_until IS NULL OR n.snoozed_until<=now())`
	}
	if len(q.Types) > 0 {
		where += ` AND n.type=ANY(` + add(q.Types) + `)`
	}
	if q.FromUserID != "" {
		where += ` AND n.actor_user_id=` + add(q.FromUserID)
	}
	if q.ProjectID != nil && *q.ProjectID > 0 {
		where += ` AND COALESCE(n.project_id,d.project_id)=` + add(*q.ProjectID)
	}
	if len(q.ProjectIDs) > 0 {
		where += ` AND COALESCE(n.project_id,d.project_id)=ANY(` + add(q.ProjectIDs) + `)`
	}
	if len(q.TeamIDs) > 0 {
		where += ` AND d.project_id IS NULL AND d.team_id=ANY(` + add(q.TeamIDs) + `)`
	}
	if q.WorkspaceID != nil && *q.WorkspaceID > 0 {
		where += ` AND COALESCE(n.workspace_id,t.workspace_id,dt.workspace_id,d.workspace_id)=` + add(*q.WorkspaceID)
	}
	return where, args
}

// InboxNotifications lists notifications with the enriched upstream shape.
func (s *Store) InboxNotifications(ctx context.Context, userID string, q NotificationQuery) ([]map[string]any, any, error) {
	if q.Limit <= 0 || q.Limit > 100 {
		q.Limit = 30
	}
	where, args := notificationWhere(userID, q)
	if q.CursorTs != nil && q.CursorID > 0 {
		tsPlaceholder := "$" + itoa(len(args)+1)
		idPlaceholder := "$" + itoa(len(args)+2)
		args = append(args, *q.CursorTs, q.CursorID)
		where += ` AND (n.created_at<` + tsPlaceholder + ` OR (n.created_at=` + tsPlaceholder + ` AND n.id<` + idPlaceholder + `))`
	}
	limitPlaceholder := "$" + itoa(len(args)+1)
	args = append(args, q.Limit)
	rows, err := s.Pool.Query(ctx, `SELECT n.id,n.type,n.actor_user_id,
		COALESCE(act.name,n.actor_name),act.image,n.read_at,n.snoozed_until,n.created_at,
		n.issue_id,i.sequence_number,i.title,c.state_type,n.source_activity_id,
		n.document_id,d.title,d.icon,n.document_comment_id::text,
		COALESCE(n.workspace_id,t.workspace_id,dt.workspace_id,d.workspace_id,0),
		COALESCE(n.project_id,d.project_id),p.key,p.name,
		CASE WHEN d.project_id IS NULL THEN d.team_id END,dt.name,
		n.from_state,n.to_state,n.reaction_emoji,n.join_request_id`+notificationFrom+`
		WHERE `+where+` ORDER BY n.created_at DESC,n.id DESC LIMIT `+limitPlaceholder, args...)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	var lastID int
	var lastTs time.Time
	for rows.Next() {
		var id int
		var typ string
		var actorID, actorName, actorImage *string
		var readAt, snoozedUntil *time.Time
		var createdAt time.Time
		var issueID, issueSeq, issueCommentID, docID, workspaceID, projectID, docTeamID, joinReqID *int
		var issueTitle, issueStateType, docTitle, docIcon, docCommentID, projectKey, projectName, docTeamName *string
		var fromState, toState, reactionEmoji *string
		if err := rows.Scan(&id, &typ, &actorID, &actorName, &actorImage, &readAt, &snoozedUntil, &createdAt,
			&issueID, &issueSeq, &issueTitle, &issueStateType, &issueCommentID,
			&docID, &docTitle, &docIcon, &docCommentID,
			&workspaceID, &projectID, &projectKey, &projectName,
			&docTeamID, &docTeamName, &fromState, &toState, &reactionEmoji, &joinReqID); err != nil {
			return nil, nil, err
		}
		typ = normalizeNotificationType(typ)
		lastID, lastTs = id, createdAt
		if actorID != nil {
			actorImage = AvatarImage(*actorID, actorImage)
		}
		wsID := 0
		if workspaceID != nil {
			wsID = *workspaceID
		}
		out = append(out, map[string]any{
			"id": id, "type": typ, "actorUserId": actorID, "actorName": actorName, "actorImage": actorImage,
			"readAt": readAt, "snoozedUntil": snoozedUntil, "createdAt": createdAt,
			"issueId": issueID, "issueSeq": issueSeq, "issueTitle": issueTitle,
			"issueStateType": issueStateType, "issueCommentId": issueCommentID,
			"documentId": docID, "documentTitle": docTitle, "documentIcon": docIcon,
			"documentCommentId": docCommentID, "workspaceId": wsID,
			"projectId": projectID, "projectKey": projectKey, "projectName": projectName,
			"documentTeamId": docTeamID, "documentTeamName": docTeamName,
			"fromState": fromState, "toState": toState, "reactionEmoji": reactionEmoji,
			"joinRequestId": joinReqID,
		})
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	var nextCursor any
	if len(out) == q.Limit && len(out) > 0 {
		nextCursor = map[string]any{"ts": lastTs, "id": lastID}
	}
	return out, nextCursor, nil
}

// UnreadNotificationsCount counts unread inbox notifications with the same scope.
func (s *Store) UnreadNotificationsCount(ctx context.Context, userID string, q NotificationQuery) (int, error) {
	q.UnreadOnly = true
	q.IncludeRead = false
	where, args := notificationWhere(userID, q)
	var n int
	err := s.Pool.QueryRow(ctx, `SELECT count(*)`+notificationFrom+` WHERE `+where, args...).Scan(&n)
	return n, err
}

func normalizeNotificationType(typ string) string {
	switch typ {
	case "issue.assigned":
		return "assigned"
	case "issue.mentioned":
		return "mentioned"
	case "issue.commented", "comment":
		return "commented"
	case "issue.state_changed", "issue.status_changed", "status_changed":
		return "state_changed"
	case "issue.reacted", "reaction":
		return "reacted"
	case "mention":
		return "mentioned"
	}
	return typ
}

// MarkNotificationsRead marks filtered notifications read and returns the count.
func (s *Store) MarkNotificationsRead(ctx context.Context, userID string, q NotificationQuery) (int, error) {
	if q.UnreadOnly {
		q.IncludeRead = false
	}
	where, args := notificationWhere(userID, q)
	res, err := s.Pool.Exec(ctx, `UPDATE notification SET read_at=now() WHERE id IN (
		SELECT n.id`+notificationFrom+` WHERE `+where+` AND n.read_at IS NULL)`, args...)
	if err != nil {
		return 0, err
	}
	return int(res.RowsAffected()), nil
}

// DeleteNotificationsByScope deletes filtered notifications and returns the count.
func (s *Store) DeleteNotificationsByScope(ctx context.Context, userID string, scope string, q NotificationQuery) (int, error) {
	where, args := notificationWhere(userID, q)
	switch scope {
	case "read":
		where += ` AND n.read_at IS NOT NULL`
	case "completed", "read-completed":
		if scope == "read-completed" {
			where += ` AND n.read_at IS NOT NULL`
		}
		where += ` AND n.issue_id IS NOT NULL AND EXISTS (SELECT 1 FROM issue ci JOIN project_column cc ON cc.id=ci.column_id WHERE ci.id=n.issue_id AND cc.state_type IN ('completed','canceled'))`
	}
	res, err := s.Pool.Exec(ctx, `DELETE FROM notification WHERE id IN (SELECT n.id`+notificationFrom+` WHERE `+where+`)`, args...)
	if err != nil {
		return 0, err
	}
	return int(res.RowsAffected()), nil
}

// NotificationExistsForUser reports whether the notification belongs to userID.
func (s *Store) NotificationExistsForUser(ctx context.Context, id int, userID string) bool {
	var ok bool
	_ = s.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM notification WHERE id=$1 AND user_id=$2)`, id, userID).Scan(&ok)
	return ok
}

// ---------------- notification preferences ----------------

// ProjectPreferencesSummary is a project row for the account preferences screen.
type ProjectPreferencesSummary struct {
	ID          int
	Name        string
	TeamID      int
	TeamName    string
	SlackTeamID *string
	Discord     bool
	Preferences map[string]any
}

// UserNotificationDefaults reads the user's saved default channel toggles.
func (s *Store) UserNotificationDefaults(ctx context.Context, userID string) map[string]any {
	saved := map[string]any{}
	if raw, err := s.Setting(ctx, "notify-prefs:"+userID); err == nil && raw != nil {
		_ = DecodeJSON(raw, &saved)
	}
	return saved
}

// SaveUserNotificationDefaults writes the default channel toggles.
func (s *Store) SaveUserNotificationDefaults(ctx context.Context, userID string, saved map[string]any) error {
	return s.SetSetting(ctx, "notify-prefs:"+userID, saved)
}

func eventTogglesFromStrings(raw []byte, enabledDefault bool) map[string]any {
	out := map[string]any{
		"assigned": enabledDefault, "mentioned": enabledDefault, "commented": enabledDefault,
		"state_changed": enabledDefault, "reacted": enabledDefault,
	}
	if len(raw) == 0 {
		return out
	}
	var list []string
	if err := DecodeJSON(raw, &list); err != nil || len(list) == 0 {
		return out
	}
	for _, k := range []string{"assigned", "mentioned", "commented", "state_changed", "reacted"} {
		out[k] = false
	}
	for _, v := range list {
		if _, ok := out[v]; ok {
			out[v] = true
		}
	}
	return out
}

func togglesToStrings(m map[string]any) []string {
	out := []string{}
	for _, k := range []string{"assigned", "mentioned", "commented", "state_changed", "reacted"} {
		if b, ok := m[k].(bool); ok && b {
			out = append(out, k)
		}
	}
	return out
}

// UserProjectNotificationPreferences reads a user's per-project channel toggles.
func (s *Store) UserProjectNotificationPreferences(ctx context.Context, userID string) ([]ProjectPreferencesSummary, error) {
	rows, err := s.Pool.Query(ctx, `SELECT p.id,p.name,t.id,t.name
		FROM project p JOIN team t ON t.id=p.team_id
		LEFT JOIN project_member pm ON pm.project_id=p.id AND pm.user_id=$1
		WHERE p.archived_at IS NULL AND (pm.user_id IS NOT NULL OR EXISTS
			(SELECT 1 FROM team_member tm WHERE tm.team_id=t.id AND tm.user_id=$1))
		ORDER BY t.name,p.name`, userID)
	if err != nil {
		return []ProjectPreferencesSummary{}, nil
	}
	defer rows.Close()
	out := []ProjectPreferencesSummary{}
	for rows.Next() {
		var p ProjectPreferencesSummary
		if err := rows.Scan(&p.ID, &p.Name, &p.TeamID, &p.TeamName); err != nil {
			continue
		}
		var email, tg, slack, discord, push []byte
		row := s.Pool.QueryRow(ctx, `SELECT email_events,telegram_events,slack_events,discord_events,push_events
			FROM user_notification_preference WHERE user_id=$1 AND project_id=$2`, userID, p.ID)
		if err := row.Scan(&email, &tg, &slack, &discord, &push); err == nil {
			p.Preferences = map[string]any{
				"emailEvents":    eventTogglesFromStrings(email, true),
				"telegramEvents": eventTogglesFromStrings(tg, true),
				"slackEvents":    eventTogglesFromStrings(slack, true),
				"discordEvents":  eventTogglesFromStrings(discord, true),
				"pushEvents":     eventTogglesFromStrings(push, true),
			}
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// SetProjectNotificationPreferences stores or deletes a per-project override.
func (s *Store) SetProjectNotificationPreferences(ctx context.Context, userID string, projectID int, prefs map[string]any) error {
	if prefs == nil {
		_, err := s.Pool.Exec(ctx, `DELETE FROM user_notification_preference WHERE user_id=$1 AND project_id=$2`, userID, projectID)
		return err
	}
	events := func(key string) any {
		if m, ok := prefs[key].(map[string]any); ok {
			return JSON(togglesToStrings(m))
		}
		return JSON([]string{"assigned", "mentioned", "commented", "state_changed", "reacted"})
	}
	_, err := s.Pool.Exec(ctx, `INSERT INTO user_notification_preference(user_id,project_id,email_events,telegram_events,
		slack_events,discord_events,push_events,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,now(),now())
		ON CONFLICT (user_id,project_id) DO UPDATE SET email_events=EXCLUDED.email_events,
		telegram_events=EXCLUDED.telegram_events,slack_events=EXCLUDED.slack_events,
		discord_events=EXCLUDED.discord_events,push_events=EXCLUDED.push_events,updated_at=now()`,
		userID, projectID, events("emailEvents"), events("telegramEvents"), events("slackEvents"),
		events("discordEvents"), events("pushEvents"))
	return err
}

// ResetProjectNotificationPreferences removes all per-project overrides.
func (s *Store) ResetProjectNotificationPreferences(ctx context.Context, userID string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM user_notification_preference WHERE user_id=$1`, userID)
	return err
}

// ProjectNotificationPreference returns the user's stored override for one project, or nil.
func (s *Store) ProjectNotificationPreference(ctx context.Context, userID string, projectID int) (map[string]any, error) {
	var email, tg, slack, discord, push []byte
	err := s.Pool.QueryRow(ctx, `SELECT email_events,telegram_events,slack_events,discord_events,push_events
		FROM user_notification_preference WHERE user_id=$1 AND project_id=$2`, userID, projectID).
		Scan(&email, &tg, &slack, &discord, &push)
	if err != nil {
		if IsNotFound(err) {
			return nil, nil
		}
		return nil, err
	}
	return map[string]any{
		"emailEvents":    eventTogglesFromStrings(email, true),
		"telegramEvents": eventTogglesFromStrings(tg, true),
		"slackEvents":    eventTogglesFromStrings(slack, true),
		"discordEvents":  eventTogglesFromStrings(discord, true),
		"pushEvents":     eventTogglesFromStrings(push, true),
	}, nil
}

// ClearNotificationSnooze removes a snooze from one notification.
func (s *Store) ClearNotificationSnooze(ctx context.Context, id int, userID string) error {
	_, err := s.Pool.Exec(ctx, `UPDATE notification SET snoozed_until=NULL WHERE id=$1 AND user_id=$2`, id, userID)
	return err
}
