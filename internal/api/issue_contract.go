package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// ---------------- issue patch ----------------

// issuePatchKey maps the upstream camelCase IssuePatch keys (and the legacy
// snake_case ones) onto the whitelisted store columns.
var issuePatchKey = map[string]string{
	"columnId": "column_id", "column_id": "column_id",
	"position": "position",
	"typeId":   "type_id", "type_id": "type_id",
	"parentId": "parent_id", "parent_id": "parent_id",
	"initiativeId": "initiative_id", "initiative_id": "initiative_id",
	"cycleId": "cycle_id", "cycle_id": "cycle_id",
	"assigneeUserId": "assignee_user_id", "assignee_user_id": "assignee_user_id",
	"delegateUserId": "delegate_user_id", "delegate_user_id": "delegate_user_id",
	"title": "title", "description": "description",
	"priority":       "priority",
	"estimatePoints": "estimate_points", "estimate_points": "estimate_points",
	"estimateMinutes": "estimate_minutes", "estimate_minutes": "estimate_minutes",
	"startDate": "start_date", "start_date": "start_date",
	"dueDate": "due_date", "due_date": "due_date",
	"archivedAt": "archived_at", "archived_at": "archived_at",
	"shareExtended": "share_extended", "share_extended": "share_extended",
	"shareExpiresAt": "share_expires_at", "share_expires_at": "share_expires_at",
}

var issuePatchDateKeys = map[string]bool{
	"start_date": true, "due_date": true, "archived_at": true, "share_expires_at": true,
}

var issuePatchIntKeys = map[string]bool{
	"column_id": true, "type_id": true, "parent_id": true, "initiative_id": true,
	"cycle_id": true, "estimate_minutes": true,
}

// normalizeIssuePatch converts a raw JSON patch into the store's column names
// and Go value types. It returns the patch and a display map keyed by the name
// the request used (for the activity log).
func normalizeIssuePatch(raw map[string]any) (store.IssuePatch, map[string]any) {
	patch := store.IssuePatch{}
	changes := map[string]any{}
	for key, value := range raw {
		column, ok := issuePatchKey[key]
		if !ok {
			continue
		}
		switch {
		case issuePatchDateKeys[column]:
			if sv, ok := value.(string); ok && strings.TrimSpace(sv) != "" {
				patch[column] = parseTimePtr(&sv)
			} else {
				patch[column] = nil
			}
		case issuePatchIntKeys[column]:
			switch n := value.(type) {
			case float64:
				patch[column] = int(n)
			case int:
				patch[column] = n
			case json.Number:
				if i, err := n.Int64(); err == nil {
					patch[column] = int(i)
				}
			default:
				patch[column] = nil
			}
		case column == "position":
			switch n := value.(type) {
			case float64:
				patch[column] = n
			case int:
				patch[column] = float64(n)
			}
		default:
			patch[column] = value
		}
		changes[key] = value
	}
	return patch, changes
}

// commentReactions is the upstream CommentReaction[] of one comment.
func (s *Server) commentReactions(ctx context.Context, a *store.Activity, viewer string) []map[string]any {
	if a.IssueID == nil {
		return []map[string]any{}
	}
	all, _ := s.Store.ReactionsRich(ctx, *a.IssueID, viewer)
	return reactionList(all, a.ID)
}

// webIssueRef is the upstream IssueRef (plus parentId for subtree rows).
func webIssueRef(x *store.IssueWithMeta) map[string]any {
	return map[string]any{
		"id": x.ID, "sequenceNumber": x.SequenceNumber, "identifier": x.Key,
		"title": x.Title, "columnId": x.ColumnID, "typeId": x.TypeID,
		"assigneeUserId": x.AssigneeUserID, "archived": x.ArchivedAt != nil,
		"source": nil, "parentId": x.ParentID,
	}
}

// ---------------- issue feed ----------------

type feedCursor struct {
	TS string `json:"ts"`
	ID int    `json:"id"`
}

type issueFeedEntry struct {
	a store.Activity
	m map[string]any
}

func reactionList(reactions map[int][]map[string]any, id int) []map[string]any {
	list := reactions[id]
	if list == nil {
		return []map[string]any{}
	}
	out := make([]map[string]any, 0, len(list))
	for _, x := range list {
		users := x["users"]
		if users == nil {
			users = []map[string]any{}
		}
		out = append(out, map[string]any{"emoji": x["emoji"], "users": users})
	}
	return out
}

// feedItemMap shapes one activity row as the upstream FeedItem the web UI reads:
// comments and change-log entries share it, and a client that reads `reactions`
// or `payload.subject` never meets a null.
func feedItemMap(a store.Activity, reactions []map[string]any) map[string]any {
	payload := a.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	delete(payload, "reactions")
	var issueIDValue any
	if a.IssueID != nil {
		issueIDValue = *a.IssueID
	}
	if reactions == nil {
		reactions = []map[string]any{}
	}
	return map[string]any{
		"id": a.ID, "issueId": issueIDValue, "kind": a.Kind, "replyToId": a.ReplyToID,
		"actorUserId": a.ActorUserID, "actorName": a.ActorName, "actorSource": a.ActorSource,
		"body": a.Body, "action": a.Action, "payload": payload, "createdAt": a.CreatedAt,
		"editedAt": a.EditedAt, "reactions": reactions, "repositoryComment": nil,
	}
}

// issueFeedEntries loads every entry of an issue's feed shaped as upstream
// FeedItem, oldest first.
func (s *Server) issueFeedEntries(ctx context.Context, issueID int, viewer string) ([]issueFeedEntry, error) {
	rows, err := s.Store.IssueFeed(ctx, issueID, 1_000_000)
	if err != nil {
		return nil, err
	}
	reactions, _ := s.Store.ReactionsRich(ctx, issueID, viewer)
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].CreatedAt.Equal(rows[j].CreatedAt) {
			return rows[i].ID < rows[j].ID
		}
		return rows[i].CreatedAt.Before(rows[j].CreatedAt)
	})
	out := make([]issueFeedEntry, 0, len(rows))
	for _, a := range rows {
		out = append(out, issueFeedEntry{a: a, m: feedItemMap(a, reactionList(reactions, a.ID))})
	}
	return out, nil
}

func feedFilterMatch(a store.Activity, filter string) bool {
	action := ""
	if a.Action != nil {
		action = *a.Action
	}
	switch filter {
	case "comments":
		return a.Kind == "comment"
	case "worklog":
		return a.Kind == "activity" && action == "worklog"
	case "history":
		return a.Kind == "activity" && action != "worklog"
	}
	return true
}

func parseFeedCursor(raw string) *feedCursor {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	if unquoted, err := strconv.Unquote(raw); err == nil {
		raw = unquoted
	}
	var c feedCursor
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		return nil
	}
	return &c
}

func parseCursorTime(raw string) (time.Time, bool) {
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05.999999-07", "2006-01-02T15:04:05.999999"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// issueFeedPage returns one upstream FeedPage worth of entries: the top-level
// entries after the cursor in the requested order, then every reply of the
// comments in the page.
func (s *Server) issueFeedPage(r *http.Request, issueID int) ([]issueFeedEntry, any, error) {
	u, _ := s.requireUser(r)
	all, err := s.issueFeedEntries(r.Context(), issueID, u.ID)
	if err != nil {
		return nil, nil, err
	}
	filter := r.URL.Query().Get("filter")
	ascending := r.URL.Query().Get("order") == "asc"
	cursor := parseFeedCursor(r.URL.Query().Get("cursor"))
	limit := queryInt(r, "limit", 25)
	if limit < 1 {
		limit = 1
	}
	if limit > 100 {
		limit = 100
	}

	top := make([]issueFeedEntry, 0, len(all))
	for _, e := range all {
		if e.a.ReplyToID != nil || !feedFilterMatch(e.a, filter) {
			continue
		}
		if cursor != nil && !cursorAfter(e.a, cursor, ascending) {
			continue
		}
		top = append(top, e)
	}
	if !ascending {
		for i, j := 0, len(top)-1; i < j; i, j = i+1, j-1 {
			top[i], top[j] = top[j], top[i]
		}
	}
	hasMore := len(top) > limit
	page := top
	if hasMore {
		page = top[:limit]
	}
	var next any
	if hasMore && len(page) > 0 {
		last := page[len(page)-1]
		next = feedCursor{TS: last.a.CreatedAt.Format(time.RFC3339Nano), ID: last.a.ID}
	}

	// Replies of any depth under the page's entries, oldest first.
	inPage := map[int]bool{}
	for _, e := range page {
		inPage[e.a.ID] = true
	}
	replies := []issueFeedEntry{}
	for _, e := range all {
		if e.a.ReplyToID == nil || inPage[e.a.ID] {
			continue
		}
		if inPage[*e.a.ReplyToID] {
			replies = append(replies, e)
			inPage[e.a.ID] = true
		}
	}
	items := make([]issueFeedEntry, 0, len(page)+len(replies))
	items = append(items, page...)
	items = append(items, replies...)
	return items, next, nil
}

// cursorAfter reports whether an entry comes after the cursor in the page order.
func cursorAfter(a store.Activity, cursor *feedCursor, ascending bool) bool {
	ts, ok := parseCursorTime(cursor.TS)
	if !ok {
		return true
	}
	if ascending {
		return a.CreatedAt.After(ts) || (a.CreatedAt.Equal(ts) && a.ID > cursor.ID)
	}
	// Newest first: keep entries older than the cursor.
	return a.CreatedAt.Before(ts) || (a.CreatedAt.Equal(ts) && a.ID < cursor.ID)
}

func (s *Server) issueFeedCountsFor(r *http.Request, issueID int) (map[string]int, error) {
	u, _ := s.requireUser(r)
	all, err := s.issueFeedEntries(r.Context(), issueID, u.ID)
	if err != nil {
		return nil, err
	}
	counts := map[string]int{"all": len(all), "comments": 0, "history": 0, "worklog": 0}
	for _, e := range all {
		action := ""
		if e.a.Action != nil {
			action = *e.a.Action
		}
		switch {
		case e.a.Kind == "comment":
			counts["comments"]++
		case action == "worklog":
			counts["worklog"]++
		case e.a.Kind == "activity":
			counts["history"]++
		}
	}
	return counts, nil
}

// issueFeedGroups splits the page into the status stretches it was written in.
func (s *Server) issueFeedGroups(r *http.Request, issueID int) ([]map[string]any, any, error) {
	page, next, err := s.issueFeedPage(r, issueID)
	if err != nil {
		return nil, nil, err
	}
	ascending := r.URL.Query().Get("order") == "asc"
	type segment struct {
		Status     any
		From       time.Time
		To         *time.Time
		DurationMs int64
		Repeat     bool
	}
	var segments []segment
	if timeline, err := s.Store.IssueTimeline(r.Context(), issueID); err == nil {
		seen := map[string]bool{}
		for _, t := range timeline {
			var status any
			key := "\x00"
			if t.ColumnName != nil {
				status = *t.ColumnName
				key = *t.ColumnName
			}
			end := time.Now()
			if t.LeftAt != nil {
				end = *t.LeftAt
			}
			duration := end.Sub(t.EnteredAt).Milliseconds()
			if duration < 0 {
				duration = 0
			}
			segments = append(segments, segment{
				Status: status, From: t.EnteredAt, To: t.LeftAt,
				DurationMs: duration, Repeat: seen[key],
			})
			seen[key] = true
		}
	}
	if len(segments) == 0 && len(page) > 0 {
		from := page[0].a.CreatedAt
		if !ascending {
			from = page[len(page)-1].a.CreatedAt
		}
		segments = append(segments, segment{Status: nil, From: from, DurationMs: 0})
	}
	if len(segments) == 0 {
		return []map[string]any{}, next, nil
	}

	groups := []map[string]any{}
	groupIndex := map[int]int{}
	groupItem := map[int][]map[string]any{}
	index := len(segments) - 1
	if ascending {
		index = 0
	}
	for _, e := range page {
		if e.a.ReplyToID != nil {
			if gi, ok := groupIndex[*e.a.ReplyToID]; ok {
				groupItem[gi] = append(groupItem[gi], e.m)
				groupIndex[e.a.ID] = gi
			}
			continue
		}
		at := e.a.CreatedAt
		if ascending {
			for index < len(segments)-1 && !segments[index+1].From.After(at) {
				index++
			}
		} else {
			for index > 0 && segments[index].From.After(at) {
				index--
			}
		}
		seg := segments[index]
		if len(groups) > 0 {
			last := groups[len(groups)-1]
			if last["from"] == seg.From {
				gi := len(groups) - 1
				groupItem[gi] = append(groupItem[gi], e.m)
				groupIndex[e.a.ID] = gi
				continue
			}
		}
		var to any
		if seg.To != nil {
			to = *seg.To
		}
		groups = append(groups, map[string]any{
			"status": seg.Status, "from": seg.From, "to": to,
			"durationMs": seg.DurationMs, "repeat": seg.Repeat,
		})
		gi := len(groups) - 1
		groupItem[gi] = []map[string]any{e.m}
		groupIndex[e.a.ID] = gi
	}
	for i := range groups {
		items := groupItem[i]
		if items == nil {
			items = []map[string]any{}
		}
		groups[i]["items"] = items
	}
	return groups, next, nil
}
