package api

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

// The public read-only share bundles. They mirror the upstream DTOs: a public
// project scaffold plus the shared issue or view, self-contained so the page
// needs no other authenticated call. A link that is not extended is redacted:
// people, planning, labels, custom fields and activity stay private.

// publicShareProject resolves the project a public bundle belongs to.
func (s *Server) publicShareProject(r *http.Request, projectID int) (*store.Project, *store.Team, *store.Workspace, error) {
	p, err := s.Store.ProjectByID(r.Context(), projectID)
	if err != nil {
		return nil, nil, nil, notFound("Not found")
	}
	team, err := s.Store.TeamByID(r.Context(), p.TeamID)
	if err != nil {
		return nil, nil, nil, notFound("Not found")
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID)
	if err != nil {
		return nil, nil, nil, notFound("Not found")
	}
	return p, team, ws, nil
}

// publicIssueBundle is the self-contained payload of a shared issue link (and
// of an issue opened from a shared board or document). keepShareToken is true
// only on the issue's own link, so a board never leaks its issues' tokens.
// onlyIssueIDs limits the relations and the subtask hierarchy to the issues a
// shared board or document shows; nil means the link is to one issue.
func (s *Server) publicIssueBundle(r *http.Request, x *store.IssueWithMeta, extended, keepShareToken bool, onlyIssueIDs map[int]bool) (map[string]any, error) {
	p, team, ws, err := s.publicShareProject(r, x.ProjectID)
	if err != nil {
		return nil, err
	}
	// Turning sharing off for the workspace closes its links.
	if !ws.SharingEnabled {
		return nil, notFound("Not found")
	}
	fallback := ""
	if x.CreatedByUserID != nil {
		fallback = *x.CreatedByUserID
	}
	u := s.publicShareUser(r, team.ID, fallback)
	scaffold, err := s.publicShareScaffold(r, p, team, ws, u, extended)
	if err != nil {
		return nil, err
	}

	issue := s.webIssueDetail(r.Context(), x)
	// A public page carries IssueRelations: no watchers, checklists,
	// development links or repository issue.
	delete(issue, "watchers")
	delete(issue, "checklists")
	delete(issue, "development")
	delete(issue, "repositoryIssue")
	issue["shareToken"] = nil
	if keepShareToken {
		issue["shareToken"] = x.ShareToken
	}
	issue["shareExtended"] = keepShareToken && x.ShareExtended

	feed := []map[string]any{}
	if extended {
		acts, _ := s.Store.IssueFeed(r.Context(), x.ID, 100)
		feed = publicFeed(acts)
	}
	if !extended {
		redactPublicIssue(issue)
	}
	filterPublicIssueRefs(issue, onlyIssueIDs, extended)
	if onlyIssueIDs == nil {
		// A link to one issue shares what is under it, not its parent.
		issue["parentId"] = nil
		issue["parent"] = nil
		issue["ancestors"] = []any{}
		if extended {
			kept := make([]map[string]any, 0, len(feed))
			for _, item := range feed {
				if shareString(item["action"]) != "parent" {
					kept = append(kept, item)
				}
			}
			feed = kept
		}
	}
	return map[string]any{"project": scaffold, "issue": issue, "feed": feed}, nil
}

// publicViewBundle is the payload of a shared saved view: the scaffold, the
// view's own header (its filters stay on the server) and the issues it shows as
// BoardIssue rows.
func (s *Server) publicViewBundle(r *http.Request, v *store.View, p *store.Project) (map[string]any, error) {
	team, ws, err := s.publicShareTeam(r, p)
	if err != nil {
		return nil, err
	}
	if !ws.SharingEnabled {
		return nil, notFound("Not found")
	}
	u := s.publicShareUser(r, team.ID, "")
	scaffold, err := s.publicShareScaffold(r, p, team, ws, u, v.ShareExtended)
	if err != nil {
		return nil, err
	}
	issues, err := s.sharedViewIssues(r.Context(), v, p)
	if err != nil {
		return nil, err
	}
	shown := map[int]bool{}
	subtaskCounts := map[int]int{}
	for i := range issues {
		shown[issues[i].ID] = true
		if issues[i].ParentID != nil {
			subtaskCounts[*issues[i].ParentID]++
		}
	}
	cards := make([]map[string]any, 0, len(issues))
	for i := range issues {
		x := &issues[i]
		m := webIssueBase(r.Context(), s, x)
		links, _ := s.Store.IssueLinksRich(r.Context(), x.ID)
		m["links"] = boardIssueLinks(links, shown)
		m["subtaskCount"] = subtaskCounts[x.ID]
		// Checklists stay private on a public board.
		m["checklists"] = []any{}
		m["shareToken"] = nil
		if !v.ShareExtended {
			redactPublicIssue(m)
		}
		cards = append(cards, m)
	}
	view := map[string]any{
		"name": v.Name, "icon": v.Icon, "display": v.Display, "extended": v.ShareExtended,
	}
	return map[string]any{"project": scaffold, "view": view, "issues": cards}, nil
}

// publicShareTeam resolves the team and workspace of a project.
func (s *Server) publicShareTeam(r *http.Request, p *store.Project) (*store.Team, *store.Workspace, error) {
	team, err := s.Store.TeamByID(r.Context(), p.TeamID)
	if err != nil {
		return nil, nil, notFound("Not found")
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID)
	if err != nil {
		return nil, nil, notFound("Not found")
	}
	return team, ws, nil
}

// sharedViewIssues lists the issues a shared view shows: the project's active
// issues with the view's filters applied on the server, so the bundle cannot
// name an issue the filter excludes.
func (s *Server) sharedViewIssues(ctx context.Context, v *store.View, p *store.Project) ([]store.IssueWithMeta, error) {
	columns, err := s.Store.Columns(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	issues, err := s.Store.ListIssues(ctx, store.IssueFilter{ProjectID: p.ID, Limit: 500})
	if err != nil {
		return nil, err
	}
	return applyPublicViewFilters(ctx, s, issues, v.Filters, columns), nil
}

// redactPublicIssue cuts an issue down to what a non-extended link exposes.
func redactPublicIssue(issue map[string]any) {
	issue["initiative"] = nil
	issue["cycle"] = nil
	issue["assigneeUserId"] = nil
	issue["delegateUserId"] = nil
	issue["createdByUserId"] = nil
	issue["labelIds"] = []int{}
	issue["fieldValues"] = []any{}
	issue["fields"] = []any{}
}

// filterPublicIssueRefs keeps an issue's relations and subtasks within the
// issues a bundle shows, and hides the people on their refs when not extended.
func filterPublicIssueRefs(issue map[string]any, only map[int]bool, extended bool) {
	shown := func(id int) bool { return only == nil || only[id] }
	cleanRef := func(ref map[string]any) map[string]any {
		if ref == nil {
			return nil
		}
		// The upstream IssueRef carries the assignee's id, never their name.
		delete(ref, "assigneeName")
		if !extended {
			ref["assigneeUserId"] = nil
		}
		return ref
	}

	links, _ := issue["links"].([]map[string]any)
	keptLinks := make([]map[string]any, 0, len(links))
	for _, link := range links {
		ref, _ := link["issue"].(map[string]any)
		if ref == nil || !shown(shareInt(ref["id"])) {
			continue
		}
		link["issue"] = cleanRef(ref)
		keptLinks = append(keptLinks, link)
	}
	issue["links"] = keptLinks

	subtasks, _ := issue["subtasks"].([]map[string]any)
	keptSubtasks := make([]map[string]any, 0, len(subtasks))
	for _, sub := range subtasks {
		if !shown(shareInt(sub["id"])) {
			continue
		}
		keptSubtasks = append(keptSubtasks, cleanRef(sub))
	}
	issue["subtasks"] = keptSubtasks

	parent, _ := issue["parent"].(map[string]any)
	if parent != nil && shown(shareInt(parent["id"])) {
		parent = cleanRef(parent)
		issue["parent"] = parent
		// A public page names the direct parent only, not the issues above it.
		issue["ancestors"] = []any{parent}
	} else {
		issue["parent"] = nil
		issue["ancestors"] = []any{}
	}
}

// boardIssueLinks turns rich issue links into the board's IssueLinkRef rows:
// how the relation reads from this issue and the id on the other end.
func boardIssueLinks(links []map[string]any, shown map[int]bool) []map[string]any {
	out := []map[string]any{}
	for _, link := range links {
		other := shareInt(link["issueId"])
		if !shown[other] {
			continue
		}
		relation := shareString(link["kind"])
		if shareString(link["direction"]) == "inward" {
			relation = inverseShareLinkKind(relation)
		}
		out = append(out, map[string]any{"id": link["id"], "relation": relation, "issueId": other})
	}
	return out
}

func inverseShareLinkKind(kind string) string {
	switch kind {
	case "blocks":
		return "blocked_by"
	case "duplicates":
		return "duplicated_by"
	}
	return kind
}

// --- view filters ---------------------------------------------------------------

// applyPublicViewFilters is the server-side copy of the web filter engine, the
// same semantics as upstream applyFilters. A view's filters can name people,
// labels and custom field values a non-extended link withholds, so they must
// run here rather than in the browser.
func applyPublicViewFilters(ctx context.Context, s *Server, issues []store.IssueWithMeta, raw map[string]any, columns []store.ProjectColumn) []store.IssueWithMeta {
	conditions := shareConditions(raw)
	if len(conditions) == 0 {
		return issues
	}
	matchAny := shareString(raw["match"]) == "any"
	stateType := map[int]string{}
	for _, c := range columns {
		stateType[c.ID] = c.StateType
	}
	fieldCache := map[int][]map[string]any{}
	fieldsOf := func(issueID int) []map[string]any {
		if fields, ok := fieldCache[issueID]; ok {
			return fields
		}
		fields, _ := s.Store.IssueFieldsFull(ctx, issueID)
		fieldCache[issueID] = fields
		return fields
	}
	out := make([]store.IssueWithMeta, 0, len(issues))
	for i := range issues {
		x := &issues[i]
		matches := func(cond map[string]any) bool {
			var fields []map[string]any
			if strings.HasPrefix(shareString(cond["field"]), "cf:") {
				fields = fieldsOf(x.ID)
			}
			return matchShareCondition(x, cond, stateType, fields)
		}
		keep := !matchAny
		for _, cond := range conditions {
			if matchAny {
				if matches(cond) {
					keep = true
					break
				}
			} else if !matches(cond) {
				keep = false
				break
			}
		}
		if keep {
			out = append(out, *x)
		}
	}
	return out
}

func shareConditions(raw map[string]any) []map[string]any {
	if raw == nil {
		return nil
	}
	list, _ := raw["conditions"].([]any)
	out := []map[string]any{}
	for _, item := range list {
		cond, ok := item.(map[string]any)
		if !ok || shareString(cond["field"]) == "" {
			continue
		}
		op := shareString(cond["op"])
		if op != "is_set" && op != "is_not_set" && len(shareValues(cond)) == 0 {
			continue
		}
		out = append(out, cond)
	}
	return out
}

func shareValues(cond map[string]any) []any {
	list, _ := cond["values"].([]any)
	return list
}

func matchShareCondition(x *store.IssueWithMeta, cond map[string]any, stateType map[int]string, fields []map[string]any) bool {
	field := shareString(cond["field"])
	op := shareString(cond["op"])
	vals := shareValues(cond)
	cfID := -1
	if strings.HasPrefix(field, "cf:") {
		if n, err := strconv.Atoi(field[3:]); err == nil {
			cfID = n
		}
	}
	isDate := cfID < 0 && (field == "dueDate" || field == "startDate" || field == "created" || field == "updated")

	if op == "before" || op == "after" {
		raw := ""
		if cfID >= 0 {
			values := shareCustomFieldValues(fields, cfID)
			if len(values) > 0 {
				raw = shareString(values[0])
			}
		} else if at, ok := shareIssueDate(x, field); ok {
			raw = at.Format("2006-01-02")
		}
		day := shareToDay(raw)
		target := ""
		if len(vals) > 0 {
			target = shareToDay(shareString(vals[0]))
		}
		if day == "" || target == "" {
			return false
		}
		if op == "before" {
			return day < target
		}
		return day > target
	}

	if op == "is_set" || op == "is_not_set" {
		var present bool
		switch {
		case cfID >= 0:
			present = shareHasValue(shareCustomFieldValues(fields, cfID))
		case isDate:
			_, present = shareIssueDate(x, field)
		default:
			present = shareHasValue(shareIssueValues(x, field, stateType))
		}
		if op == "is_set" {
			return present
		}
		return !present
	}

	if op == "contains" || op == "not_contains" {
		text := ""
		if cfID >= 0 {
			values := shareCustomFieldValues(fields, cfID)
			if len(values) > 0 {
				text = strings.ToLower(shareString(values[0]))
			}
		}
		needle := ""
		if len(vals) > 0 {
			needle = strings.ToLower(shareString(vals[0]))
		}
		has := needle != "" && strings.Contains(text, needle)
		if op == "contains" {
			return has
		}
		return !has
	}

	issueValues := shareIssueValues(x, field, stateType)
	if cfID >= 0 {
		issueValues = shareCustomFieldValues(fields, cfID)
	}
	overlaps := false
	for _, want := range vals {
		for _, got := range issueValues {
			if shareValueEqual(want, got) {
				overlaps = true
			}
		}
	}
	if op == "is" {
		return overlaps
	}
	return !overlaps
}

func shareIssueValues(x *store.IssueWithMeta, field string, stateType map[int]string) []any {
	switch field {
	case "status":
		return []any{x.ColumnID}
	case "statusType":
		if st, ok := stateType[x.ColumnID]; ok {
			return []any{st}
		}
		return []any{nil}
	case "assignee":
		return []any{shareNullable(x.AssigneeUserID)}
	case "delegate":
		return []any{shareNullable(x.DelegateUserID)}
	case "creator":
		return []any{shareNullable(x.CreatedByUserID)}
	case "source":
		return []any{nil}
	case "priority":
		return []any{shareNullable(x.Priority)}
	case "type":
		return []any{shareNullableInt(x.TypeID)}
	case "initiative":
		return []any{shareNullableInt(x.InitiativeID)}
	case "cycle":
		return []any{shareNullableInt(x.CycleID)}
	case "labels":
		if len(x.LabelIDs) == 0 {
			return []any{nil}
		}
		out := make([]any, 0, len(x.LabelIDs))
		for _, id := range x.LabelIDs {
			out = append(out, id)
		}
		return out
	}
	return nil
}

func shareIssueDate(x *store.IssueWithMeta, field string) (time.Time, bool) {
	switch field {
	case "dueDate":
		if x.DueDate != nil {
			return *x.DueDate, true
		}
	case "startDate":
		if x.StartDate != nil {
			return *x.StartDate, true
		}
	case "created":
		return x.CreatedAt, true
	case "updated":
		return x.UpdatedAt, true
	}
	return time.Time{}, false
}

func shareCustomFieldValues(fields []map[string]any, fieldID int) []any {
	for _, f := range fields {
		if shareInt(f["fieldId"]) != fieldID {
			continue
		}
		out := []any{}
		if opts, ok := f["optionIds"].([]int); ok {
			for _, id := range opts {
				out = append(out, id)
			}
		}
		if users, ok := f["userIds"].([]string); ok {
			for _, id := range users {
				out = append(out, id)
			}
		}
		if len(out) == 0 {
			out = append(out, f["value"])
		}
		return out
	}
	return []any{nil}
}

func shareHasValue(values []any) bool {
	for _, v := range values {
		if v != nil && shareString(v) != "" {
			return true
		}
	}
	return false
}

func shareValueEqual(a, b any) bool {
	return shareCanon(a) == shareCanon(b)
}

func shareCanon(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	case float32:
		return strconv.FormatFloat(float64(x), 'f', -1, 32)
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case bool:
		if x {
			return "true"
		}
		return "false"
	}
	return fmt.Sprint(v)
}

func shareToDay(v string) string {
	if len(v) >= 10 {
		return v[:10]
	}
	return v
}

func shareString(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case *string:
		if x == nil {
			return ""
		}
		return *x
	}
	return fmt.Sprint(v)
}

func shareInt(v any) int {
	switch x := v.(type) {
	case int:
		return x
	case int64:
		return int(x)
	case float64:
		return int(x)
	case string:
		n, _ := strconv.Atoi(x)
		return n
	}
	return 0
}

func shareNullable(v *string) any {
	if v == nil {
		return nil
	}
	return *v
}

func shareNullableInt(v *int) any {
	if v == nil {
		return nil
	}
	return *v
}
