package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerIssues(mux *http.ServeMux) {
	mux.HandleFunc("GET /issues", s.h(s.listAllIssues))
	mux.HandleFunc("GET /issues/search", s.h(s.searchAllIssues))
	mux.HandleFunc("GET /issues/favorites", s.h(s.listFavoriteIssues))
	mux.HandleFunc("PUT /issues/favorites/reorder", s.h(s.reorderFavorites))

	mux.HandleFunc("POST /projects/{projectRef}/issues", s.h(s.createIssue))
	mux.HandleFunc("GET /projects/{projectRef}/issues", s.h(s.listProjectIssues))
	mux.HandleFunc("GET /projects/{projectRef}/issues/search", s.h(s.searchProjectIssues))
	mux.HandleFunc("GET /projects/{projectRef}/issues/board", s.h(s.boardIssues))
	mux.HandleFunc("GET /projects/{projectRef}/issues/archived", s.h(s.archivedIssues))
	mux.HandleFunc("GET /projects/{projectRef}/issues/subtree", s.h(s.subtreeIssues))
	mux.HandleFunc("GET /projects/{projectRef}/issues/{sequenceNumber}", s.h(s.getProjectIssue))
	mux.HandleFunc("PATCH /projects/{projectRef}/issues/bulk", s.h(s.bulkUpdate))
	mux.HandleFunc("POST /projects/{projectRef}/issues/bulk/complete", s.h(s.bulkComplete))
	mux.HandleFunc("POST /projects/{projectRef}/issues/bulk/labels", s.h(s.bulkLabels))
	mux.HandleFunc("POST /projects/{projectRef}/issues/bulk/archive", s.h(s.bulkArchive))
	mux.HandleFunc("POST /projects/{projectRef}/issues/bulk/delete", s.h(s.bulkDelete))
	mux.HandleFunc("POST /projects/{projectRef}/issues/subtasks/move", s.h(s.moveSubtasks))

	mux.HandleFunc("GET /issues/{issueId}", s.h(s.getIssue))
	mux.HandleFunc("PATCH /issues/{issueId}", s.h(s.updateIssue))
	mux.HandleFunc("DELETE /issues/{issueId}", s.h(s.deleteIssue))
	mux.HandleFunc("POST /issues/{issueId}/archive", s.h(s.archiveIssue))
	mux.HandleFunc("POST /issues/{issueId}/restore", s.h(s.restoreIssue))
	mux.HandleFunc("POST /issues/{issueId}/move", s.h(s.moveIssue))
	mux.HandleFunc("PUT /issues/{issueId}/fields/{fieldId}", s.h(s.setIssueField))
	mux.HandleFunc("GET /issues/{issueId}/links", s.h(s.listIssueLinks))
	mux.HandleFunc("POST /issues/{issueId}/links", s.h(s.linkIssue))
	mux.HandleFunc("DELETE /issues/{issueId}/links/{linkId}", s.h(s.unlinkIssue))
	mux.HandleFunc("GET /issues/{issueId}/development", s.h(s.listIssueGitLinks))
	mux.HandleFunc("DELETE /issues/{issueId}/development/{linkId}", s.h(s.unlinkIssueDev))

	mux.HandleFunc("PUT /issues/{issueId}/favorite", s.h(s.addFavorite))
	mux.HandleFunc("DELETE /issues/{issueId}/favorite", s.h(s.removeFavorite))
	mux.HandleFunc("POST /issues/{issueId}/watch", s.h(s.watchIssue))
	mux.HandleFunc("DELETE /issues/{issueId}/watch", s.h(s.unwatchIssue))
	mux.HandleFunc("PUT /issues/{issueId}/watchers/{userId}", s.h(s.addWatcher))
	mux.HandleFunc("DELETE /issues/{issueId}/watchers/{userId}", s.h(s.removeWatcher))
	mux.HandleFunc("GET /issues/{issueId}/watchers", s.h(s.listWatchers))

	mux.HandleFunc("GET /issues/{issueId}/feed", s.h(s.issueFeed))
	mux.HandleFunc("GET /issues/{issueId}/feed/grouped", s.h(s.issueFeedGrouped))
	mux.HandleFunc("GET /issues/{issueId}/feed/counts", s.h(s.issueFeedCounts))
	mux.HandleFunc("POST /issues/{issueId}/comments", s.h(s.addComment))
	mux.HandleFunc("PATCH /comments/{commentId}", s.h(s.editComment))
	mux.HandleFunc("DELETE /comments/{commentId}", s.h(s.deleteComment))
	mux.HandleFunc("POST /comments/{commentId}/reactions", s.h(s.reactComment))
	mux.HandleFunc("DELETE /comments/{commentId}/reactions/{emoji}", s.h(s.unreactComment))

	mux.HandleFunc("GET /issues/{issueId}/timeline", s.h(s.issueTimeline))
	mux.HandleFunc("GET /issues/{issueId}/cycles", s.h(s.issueCycles))
	mux.HandleFunc("GET /issues/{issueId}/agent-runs", s.h(s.issueAgentRuns))
	mux.HandleFunc("GET /issues/{issueId}/agent-runs/{runId}/trace", s.h(s.issueRunTrace))
	mux.HandleFunc("GET /issues/{issueId}/worklogs", s.h(s.listWorklogs))
	mux.HandleFunc("POST /issues/{issueId}/worklogs", s.h(s.addWorklog))
	mux.HandleFunc("PATCH /worklogs/{worklogId}", s.h(s.updateWorklog))
	mux.HandleFunc("DELETE /worklogs/{worklogId}", s.h(s.deleteWorklog))

	mux.HandleFunc("GET /issues/{issueId}/checklists", s.h(s.listChecklists))
	mux.HandleFunc("POST /issues/{issueId}/checklists", s.h(s.createChecklist))
	mux.HandleFunc("PATCH /checklists/{checklistId}", s.h(s.renameChecklist))
	mux.HandleFunc("DELETE /checklists/{checklistId}", s.h(s.deleteChecklist))
	mux.HandleFunc("POST /checklists/{checklistId}/items", s.h(s.addChecklistItem))
	mux.HandleFunc("POST /checklists/{checklistId}/items/batch", s.h(s.batchChecklistItems))
	mux.HandleFunc("PATCH /checklists/items/{itemId}", s.h(s.updateChecklistItem))
	mux.HandleFunc("DELETE /checklists/items/{itemId}", s.h(s.deleteChecklistItem))

	mux.HandleFunc("GET /issues/{issueId}/attachments", s.h(s.listAttachments))
	mux.HandleFunc("POST /issues/{issueId}/attachments", s.h(s.uploadAttachment))
	mux.HandleFunc("POST /issues/{issueId}/attachments/import", s.h(s.importAttachment))
	mux.HandleFunc("DELETE /issues/{issueId}/attachments/{attachmentId}", s.h(s.deleteAttachmentRow))
	mux.HandleFunc("GET /issues/{issueId}/images", s.h(s.issueImages))

	mux.HandleFunc("POST /issues/{issueId}/runs", s.h(s.startIssueRun))
	mux.HandleFunc("POST /issues/{issueId}/share", s.h(s.shareIssue))
	mux.HandleFunc("DELETE /issues/{issueId}/share", s.h(s.unshareIssue))
}

// resolveIssue loads an issue and asserts project access.
func (s *Server) resolveIssue(r *http.Request) (*store.IssueWithMeta, *store.Project, error) {
	id, err := pathInt(r, "issueId")
	if err != nil {
		return nil, nil, badRequest("Invalid issue id")
	}
	x, err := s.Store.IssueByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Issue not found")
	}
	p, _, _, err := s.projectByID(r, x.ProjectID)
	if err != nil {
		return nil, nil, notFound("Issue not found")
	}
	return x, p, nil
}

func (s *Server) projectByID(r *http.Request, projectID int) (*store.Project, *store.Team, *store.Workspace, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, nil, err
	}
	p, err := s.Store.ProjectByID(r.Context(), projectID)
	if err != nil {
		return nil, nil, nil, notFound("Project not found")
	}
	team, err := s.Store.TeamByID(r.Context(), p.TeamID)
	if err != nil {
		return nil, nil, nil, notFound("Project not found")
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), team.WorkspaceID)
	if err != nil {
		return nil, nil, nil, notFound("Project not found")
	}
	if !s.canAccessProject(r, u, p, team, ws) {
		return nil, nil, nil, notFound("Project not found")
	}
	return p, team, ws, nil
}

// issueFilterFromQuery parses the common list filters.
func issueFilterFromQuery(r *http.Request, p *store.Project) store.IssueFilter {
	f := store.IssueFilter{ProjectID: p.ID, Limit: queryInt(r, "limit", 200), Offset: queryInt(r, "offset", 0),
		Order: r.URL.Query().Get("order"), Search: strings.TrimSpace(r.URL.Query().Get("search"))}
	q := r.URL.Query()
	if v := q.Get("columnId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.ColumnID = &n
		}
	}
	if v := q.Get("assigneeUserId"); v != "" {
		if v == "none" {
			f.Unassigned = true
		} else if v == "me" {
			if u := userFromReq(r); u != nil {
				f.AssigneeID = &u.ID
			}
		} else {
			f.AssigneeID = &v
		}
	}
	if v := q.Get("priority"); v != "" {
		f.Priority = &v
	}
	if v := q.Get("cycleId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.CycleID = &n
		}
	}
	if v := q.Get("initiativeId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.InitiativeID = &n
		}
	}
	if v := q.Get("typeId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.TypeID = &n
		}
	}
	if v := q.Get("parentId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.ParentID = &n
		}
	}
	if v := q.Get("labelId"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			f.LabelID = &n
		}
	}
	f.OnlyRoots = queryBool(r, "roots") || queryBool(r, "onlyRoots")
	f.Archived = queryBool(r, "archived")
	if u := userFromReq(r); u != nil && queryBool(r, "favorites") {
		f.FavoritesOf = u.ID
	}
	return f
}

func userFromReq(r *http.Request) *store.User {
	return authUser(r)
}

func (s *Server) listProjectIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	f := issueFilterFromQuery(r, p)
	issues, err := s.Store.ListIssues(r.Context(), f)
	if err != nil {
		return err
	}
	return s.ok(w, issues)
}

func (s *Server) getProjectIssue(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	seq, err := strconv.Atoi(r.PathValue("sequenceNumber"))
	if err != nil {
		return badRequest("Invalid issue number")
	}
	x, err := s.Store.IssueByNumber(r.Context(), p.ID, seq)
	if err != nil {
		return notFound("Issue not found")
	}
	return s.ok(w, x)
}

func (s *Server) boardIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	f := issueFilterFromQuery(r, p)
	issues, err := s.Store.ListIssues(r.Context(), f)
	if err != nil {
		return err
	}
	byColumn := map[int][]store.IssueWithMeta{}
	for _, x := range issues {
		byColumn[x.ColumnID] = append(byColumn[x.ColumnID], x)
	}
	return s.ok(w, map[string]any{"columns": cols, "issues": byColumn})
}

func (s *Server) archivedIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	f := issueFilterFromQuery(r, p)
	f.Archived = true
	issues, err := s.Store.ListIssues(r.Context(), f)
	if err != nil {
		return err
	}
	return s.ok(w, issues)
}

func (s *Server) subtreeIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	ids := r.URL.Query()["id"]
	var out []store.IssueWithMeta
	for _, raw := range ids {
		id, err := strconv.Atoi(raw)
		if err != nil {
			continue
		}
		children, err := s.Store.Subtasks(r.Context(), id)
		if err != nil {
			continue
		}
		for _, c := range children {
			if c.ProjectID == p.ID {
				out = append(out, c)
			}
		}
	}
	if out == nil {
		out = []store.IssueWithMeta{}
	}
	return s.ok(w, out)
}

func (s *Server) searchProjectIssues(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	res, err := s.Store.SearchIssues(r.Context(), []int{p.ID}, r.URL.Query().Get("q"), queryInt(r, "limit", 25))
	if err != nil {
		return err
	}
	return s.ok(w, res)
}

func (s *Server) listAllIssues(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	all := []store.IssueWithMeta{}
	for _, p := range projects {
		f := issueFilterFromQuery(r, &p)
		if f.FavoritesOf == "" && !queryBool(r, "all") {
			f.AssigneeID = &u.ID
		}
		issues, err := s.Store.ListIssues(r.Context(), f)
		if err != nil {
			continue
		}
		all = append(all, issues...)
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].UpdatedAt.After(all[j].UpdatedAt) })
	if len(all) > queryInt(r, "limit", 100) {
		all = all[:queryInt(r, "limit", 100)]
	}
	return s.ok(w, all)
}

func (s *Server) searchAllIssues(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	ids := make([]int, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	res, err := s.Store.SearchIssues(r.Context(), ids, r.URL.Query().Get("q"), queryInt(r, "limit", 25))
	if err != nil {
		return err
	}
	return s.ok(w, res)
}

func (s *Server) listFavoriteIssues(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ids, err := s.Store.FavoriteIssueIDs(r.Context(), u.ID)
	if err != nil {
		return err
	}
	out := []store.IssueWithMeta{}
	for _, id := range ids {
		if x, err := s.Store.IssueByID(r.Context(), id); err == nil {
			if _, _, _, err := s.projectByID(r, x.ProjectID); err == nil {
				out = append(out, *x)
			}
		}
	}
	return s.ok(w, out)
}

func (s *Server) reorderFavorites(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		IDs []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.ReorderFavorites(r.Context(), u.ID, in.IDs); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

type issueInput struct {
	Title           string   `json:"title"`
	Description     string   `json:"description"`
	ColumnID        int      `json:"columnId"`
	TypeID          *int     `json:"typeId"`
	Priority        *string  `json:"priority"`
	AssigneeUserID  *string  `json:"assigneeUserId"`
	DelegateUserID  *string  `json:"delegateUserId"`
	ParentID        *int     `json:"parentId"`
	CycleID         *int     `json:"cycleId"`
	InitiativeID    *int     `json:"initiativeId"`
	EstimatePoints  *float64 `json:"estimatePoints"`
	EstimateMinutes *int     `json:"estimateMinutes"`
	StartDate       *string  `json:"startDate"`
	DueDate         *string  `json:"dueDate"`
	LabelIDs        []int    `json:"labelIds"`
	Position        *float64 `json:"position"`
}

func parseTimePtr(s *string) *time.Time {
	if s == nil || strings.TrimSpace(*s) == "" {
		return nil
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05Z07:00", "2006-01-02"} {
		if t, err := time.Parse(layout, *s); err == nil {
			return &t
		}
	}
	return nil
}

func (s *Server) createIssue(w http.ResponseWriter, r *http.Request) error {
	p, team, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in issueInput
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		return badRequest("An issue needs a title")
	}
	cols, err := s.Store.Columns(r.Context(), p.ID)
	if err != nil || len(cols) == 0 {
		return badRequest("This project has no workflow states yet")
	}
	columnID := in.ColumnID
	if columnID == 0 {
		columnID = cols[0].ID
		for _, c := range cols {
			if c.StateType == "unstarted" || c.StateType == "backlog" {
				columnID = c.ID
				break
			}
		}
	}
	x := &store.Issue{ProjectID: p.ID, Title: strings.TrimSpace(in.Title), Description: in.Description,
		TypeID: in.TypeID, InitiativeID: in.InitiativeID, CycleID: in.CycleID, ParentID: in.ParentID,
		AssigneeUserID: in.AssigneeUserID, DelegateUserID: in.DelegateUserID, Priority: in.Priority,
		EstimatePoints: in.EstimatePoints, EstimateMinutes: in.EstimateMinutes,
		StartDate: parseTimePtr(in.StartDate), DueDate: parseTimePtr(in.DueDate)}
	if x.TypeID == nil {
		if id := s.Store.DefaultIssueType(r.Context(), p.ID); id != 0 {
			x.TypeID = &id
		}
	}
	if err := s.Store.CreateIssue(r.Context(), x, columnID, u.ID); err != nil {
		return err
	}
	if len(in.LabelIDs) > 0 {
		_ = s.Store.SetIssueLabels(r.Context(), x.ID, in.LabelIDs)
	}
	_ = s.Store.WatchIssue(r.Context(), x.ID, u.ID)
	s.Store.LogActivity(r.Context(), &x.ID, u, "issue.created", map[string]any{"title": x.Title})
	full, err := s.Store.IssueByID(r.Context(), x.ID)
	if err != nil {
		return err
	}
	s.dispatch(r, p, full, "issue.created", u, nil)
	s.triggerAgents(r, p, full, team, u, "issue.created")
	return s.created(w, full)
}

func (s *Server) updateIssue(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var raw map[string]any
	if err := decodeJSON(r, &raw); err != nil {
		return err
	}
	var labelIDs []int
	if v, ok := raw["labelIds"]; ok {
		if arr, ok := v.([]any); ok {
			for _, n := range arr {
				if f, ok := n.(float64); ok {
					labelIDs = append(labelIDs, int(f))
				}
			}
		}
		delete(raw, "labelIds")
	}
	patch := store.IssuePatch{}
	changes := map[string]any{}
	for k, v := range raw {
		switch k {
		case "startDate", "dueDate":
			if sv, ok := v.(string); ok {
				patch[k] = parseTimePtr(&sv)
				changes[k] = sv
			} else {
				patch[k] = nil
				changes[k] = nil
			}
		case "title":
			if sv, ok := v.(string); ok && strings.TrimSpace(sv) == "" {
				return badRequest("An issue needs a title")
			}
			patch[k] = v
			changes[k] = v
		default:
			patch[k] = v
			changes[k] = v
		}
	}
	if _, err := s.Store.UpdateIssue(r.Context(), x.ID, patch); err != nil {
		return err
	}
	if labelIDs != nil {
		if err := s.Store.SetIssueLabels(r.Context(), x.ID, labelIDs); err != nil {
			return err
		}
	}
	if cid, ok := patch["column_id"]; ok {
		if f, ok := cid.(float64); ok {
			_ = s.Store.SetIssueColumn(r.Context(), x.ID, int(f), x.Position)
		}
	}
	full, err := s.Store.IssueByID(r.Context(), x.ID)
	if err != nil {
		return err
	}
	if len(changes) > 0 {
		s.Store.LogActivity(r.Context(), &x.ID, u, "issue.updated", map[string]any{"fields": changes})
	}
	s.dispatch(r, p, full, "issue.updated", u, map[string]any{"changes": changes})
	if v, ok := raw["assignee_user_id"]; ok && v != nil {
		if sv, ok := v.(string); ok && sv != u.ID {
			s.notifyMention(r, p, full, sv, u)
		}
	}
	if body, _ := raw["description"].(string); body != "" {
		s.notifyMentions(r, p, full, body, u)
	}
	return s.ok(w, full)
}

func (s *Server) deleteIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if err := s.Store.DeleteIssue(r.Context(), x.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "actor": u.ID})
}

func (s *Server) archiveIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	if err := s.Store.ArchiveIssue(r.Context(), x.ID, true); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) restoreIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	if err := s.Store.ArchiveIssue(r.Context(), x.ID, false); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) moveIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		ProjectID int    `json:"projectId"`
		Project   string `json:"project"`
		ColumnID  int    `json:"columnId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	var target *store.Project
	if in.Project != "" {
		p, _, _, err := s.project(r, in.Project)
		if err != nil {
			return notFound("Target project not found")
		}
		target = p
	} else if in.ProjectID > 0 {
		p, _, _, err := s.projectByID(r, in.ProjectID)
		if err != nil {
			return notFound("Target project not found")
		}
		target = p
	} else {
		return badRequest("Choose a destination project")
	}
	cols, _ := s.Store.Columns(r.Context(), target.ID)
	if len(cols) == 0 {
		return badRequest("Target project has no workflow states")
	}
	columnID := in.ColumnID
	valid := false
	for _, c := range cols {
		if c.ID == columnID {
			valid = true
		}
	}
	if !valid {
		columnID = cols[0].ID
	}
	moved, err := s.Store.MoveIssueToProject(r.Context(), x.ID, target.ID, columnID)
	if err != nil {
		return err
	}
	return s.ok(w, moved)
}

func (s *Server) setIssueField(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	fieldID, err := pathInt(r, "fieldId")
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetIssueFieldValue(r.Context(), x.ID, fieldID, in); err != nil {
		return err
	}
	values, err := s.Store.IssueFieldValues(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, values)
}

func (s *Server) listIssueLinks(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	links, err := s.Store.IssueLinks(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, links)
}

func (s *Server) linkIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		TargetID  int    `json:"targetId"`
		TargetKey string `json:"targetKey"`
		Kind      string `json:"kind"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	target := in.TargetID
	if target == 0 && in.TargetKey != "" {
		parts := strings.SplitN(in.TargetKey, "-", 2)
		if len(parts) == 2 {
			seq, _ := strconv.Atoi(parts[1])
			if tp, _, _, err := s.project(r, parts[0]); err == nil {
				if ti, err := s.Store.IssueByNumber(r.Context(), tp.ID, seq); err == nil {
					target = ti.ID
				}
			}
		}
	}
	if target == 0 {
		return badRequest("Choose an issue to link")
	}
	if in.Kind == "" {
		in.Kind = "relates"
	}
	if err := s.Store.LinkIssues(r.Context(), x.ID, target, in.Kind); err != nil {
		return err
	}
	links, _ := s.Store.IssueLinks(r.Context(), x.ID)
	return s.ok(w, links)
}

func (s *Server) unlinkIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	linkID, err := pathInt(r, "linkId")
	if err != nil {
		return err
	}
	if err := s.Store.UnlinkIssues(r.Context(), x.ID, linkID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listIssueGitLinks(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	links, err := s.Store.GitLinks(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, links)
}

func (s *Server) unlinkIssueDev(w http.ResponseWriter, r *http.Request) error {
	return s.unlinkIssue(w, r)
}

func (s *Server) addFavorite(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, map[string]any{"ok": s.Store.ToggleIssueFavorite(r.Context(), x.ID, u.ID) == nil})
}

func (s *Server) removeFavorite(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, map[string]any{"ok": s.Store.UnfavoriteIssue(r.Context(), x.ID, u.ID) == nil})
}

func (s *Server) watchIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, map[string]any{"ok": s.Store.WatchIssue(r.Context(), x.ID, u.ID) == nil})
}

func (s *Server) unwatchIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, map[string]any{"ok": s.Store.UnwatchIssue(r.Context(), x.ID, u.ID) == nil})
}

func (s *Server) addWatcher(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.WatchIssue(r.Context(), x.ID, r.PathValue("userId")) == nil})
}

func (s *Server) removeWatcher(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.UnwatchIssue(r.Context(), x.ID, r.PathValue("userId")) == nil})
}

func (s *Server) listWatchers(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	watchers, err := s.Store.Watchers(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, watchers)
}

func (s *Server) issueFeed(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	feed, err := s.Store.IssueFeed(r.Context(), x.ID, queryInt(r, "limit", 300))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	reactions, _ := s.Store.IssueReactions(r.Context(), x.ID, u.ID)
	for i := range feed {
		feed[i].Payload["reactions"] = reactions[feed[i].ID]
	}
	return s.ok(w, feed)
}

func (s *Server) issueFeedGrouped(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	feed, err := s.Store.IssueFeed(r.Context(), x.ID, queryInt(r, "limit", 300))
	if err != nil {
		return err
	}
	var comments, activity []store.Activity
	for _, a := range feed {
		if a.Kind == "comment" {
			comments = append(comments, a)
		} else {
			activity = append(activity, a)
		}
	}
	return s.ok(w, map[string]any{"comments": comments, "activity": activity})
}

func (s *Server) issueFeedCounts(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	feed, err := s.Store.IssueFeed(r.Context(), x.ID, 5000)
	if err != nil {
		return err
	}
	comments := 0
	for _, a := range feed {
		if a.Kind == "comment" {
			comments++
		}
	}
	return s.ok(w, map[string]any{"comments": comments, "activity": len(feed) - comments})
}

func (s *Server) addComment(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Body    string `json:"body"`
		ReplyTo *int   `json:"replyToId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Body) == "" {
		return badRequest("Write something first")
	}
	a, err := s.Store.AddComment(r.Context(), &x.ID, nil, u, in.Body, in.ReplyTo)
	if err != nil {
		return err
	}
	_ = s.Store.WatchIssue(r.Context(), x.ID, u.ID)
	s.dispatch(r, p, x, "issue.commented", u, map[string]any{"body": in.Body})
	s.notifyMentions(r, p, x, in.Body, u)
	s.triggerAgents(r, p, x, nil, u, "mention")
	return s.created(w, a)
}

// commentIssue resolves the issue for a comment id.
func (s *Server) commentIssue(r *http.Request) (*store.Activity, *store.IssueWithMeta, *store.Project, error) {
	id, err := pathInt(r, "commentId")
	if err != nil {
		return nil, nil, nil, badRequest("Invalid comment")
	}
	a, err := s.Store.CommentByID(r.Context(), id)
	if err != nil {
		return nil, nil, nil, notFound("Comment not found")
	}
	if a.IssueID == nil {
		return nil, nil, nil, notFound("Comment not found")
	}
	x, err := s.Store.IssueByID(r.Context(), *a.IssueID)
	if err != nil {
		return nil, nil, nil, notFound("Comment not found")
	}
	p, _, _, err := s.projectByID(r, x.ProjectID)
	if err != nil {
		return nil, nil, nil, notFound("Comment not found")
	}
	return a, x, p, nil
}

func (s *Server) editComment(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.commentIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if a.ActorUserID == nil || *a.ActorUserID != u.ID {
		return forbidden("You can only edit your own comments")
	}
	var in struct {
		Body string `json:"body"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Body) == "" {
		return badRequest("Comment cannot be empty")
	}
	if err := s.Store.EditComment(r.Context(), a.ID, in.Body); err != nil {
		return err
	}
	out, _ := s.Store.CommentByID(r.Context(), a.ID)
	return s.ok(w, out)
}

func (s *Server) deleteComment(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.commentIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	if a.ActorUserID == nil || (*a.ActorUserID != u.ID && u.Role != "admin") {
		return forbidden("You can only delete your own comments")
	}
	if err := s.Store.DeleteComment(r.Context(), a.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) reactComment(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.commentIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Emoji string `json:"emoji"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Emoji == "" {
		return badRequest("Choose an emoji")
	}
	if err := s.Store.React(r.Context(), a.ID, u.ID, in.Emoji); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) unreactComment(w http.ResponseWriter, r *http.Request) error {
	a, _, _, err := s.commentIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	emoji := r.PathValue("emoji")
	if err := s.Store.Unreact(r.Context(), a.ID, u.ID, emoji); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) issueTimeline(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	items, err := s.Store.IssueTimeline(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) issueCycles(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	rows, err := s.Store.IssueCycleHistory(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, rows)
}

func (s *Server) issueAgentRuns(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	runs, err := s.Store.RunsForIssue(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, runs)
}

func (s *Server) issueRunTrace(w http.ResponseWriter, r *http.Request) error {
	runID, err := pathInt(r, "runId")
	if err != nil {
		return err
	}
	trace, err := s.Store.RunTrace(r.Context(), runID, 1)
	if err != nil {
		trace, _ = s.Store.RunTrace(r.Context(), runID, 0)
	}
	if trace == nil {
		trace = map[string]any{}
	}
	return s.ok(w, trace)
}

func (s *Server) listWorklogs(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	logs, err := s.Store.Worklogs(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, logs)
}

func (s *Server) addWorklog(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Minutes int    `json:"minutes"`
		Note    string `json:"note"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Minutes <= 0 {
		return badRequest("Log at least one minute")
	}
	if err := s.Store.AddWorklog(r.Context(), x.ID, u.ID, in.Minutes, in.Note); err != nil {
		return err
	}
	logs, _ := s.Store.Worklogs(r.Context(), x.ID)
	return s.created(w, logs)
}

func (s *Server) updateWorklog(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "worklogId")
	if err != nil {
		return err
	}
	if _, err := s.Store.WorklogIssue(r.Context(), id); err != nil {
		return notFound("Time entry not found")
	}
	var in struct {
		Minutes *int    `json:"minutes"`
		Note    *string `json:"note"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateWorklog(r.Context(), id, in.Minutes, in.Note, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteWorklog(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "worklogId")
	if err != nil {
		return err
	}
	if _, err := s.Store.WorklogIssue(r.Context(), id); err != nil {
		return notFound("Time entry not found")
	}
	if err := s.Store.DeleteWorklog(r.Context(), id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- checklists ----------------

func (s *Server) listChecklists(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	lists, err := s.Store.Checklists(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, lists)
}

func (s *Server) createChecklist(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = "Checklist"
	}
	id, err := s.Store.CreateChecklist(r.Context(), x.ID, in.Title)
	if err != nil {
		return err
	}
	lists, _ := s.Store.Checklists(r.Context(), x.ID)
	return s.created(w, map[string]any{"id": id, "checklists": lists})
}

func (s *Server) renameChecklist(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "checklistId")
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.RenameChecklist(r.Context(), id, in.Title); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteChecklist(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "checklistId")
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.DeleteChecklist(r.Context(), id) == nil})
}

func (s *Server) addChecklistItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "checklistId")
	if err != nil {
		return err
	}
	var in struct {
		Title string `json:"title"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		return badRequest("Write the item first")
	}
	itemID, err := s.Store.AddChecklistItem(r.Context(), id, in.Title)
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": itemID, "title": in.Title, "done": false})
}

func (s *Server) batchChecklistItems(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "checklistId")
	if err != nil {
		return err
	}
	var in struct {
		Items []string `json:"items"`
		Text  string   `json:"text"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	items := in.Items
	if in.Text != "" {
		for _, line := range strings.Split(in.Text, "\n") {
			if strings.TrimSpace(line) != "" {
				items = append(items, strings.TrimSpace(line))
			}
		}
	}
	for _, title := range items {
		if _, err := s.Store.AddChecklistItem(r.Context(), id, title); err != nil {
			return err
		}
	}
	return s.ok(w, map[string]any{"ok": true, "count": len(items)})
}

func (s *Server) updateChecklistItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "itemId")
	if err != nil {
		return err
	}
	var in struct {
		Title *string `json:"title"`
		Done  *bool   `json:"done"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateChecklistItem(r.Context(), id, in.Title, in.Done); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteChecklistItem(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "itemId")
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": s.Store.DeleteChecklistItem(r.Context(), id) == nil})
}

// ---------------- bulk ----------------

func bulkIDs(r *http.Request) ([]int, error) {
	var in struct {
		IDs      []int `json:"ids"`
		IssueIDs []int `json:"issueIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return nil, err
	}
	ids := in.IDs
	if len(ids) == 0 {
		ids = in.IssueIDs
	}
	if len(ids) == 0 {
		return nil, badRequest("Select at least one issue")
	}
	return ids, nil
}

func (s *Server) bulkUpdate(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		IDs    []int          `json:"ids"`
		Patch  map[string]any `json:"patch"`
		Fields map[string]any `json:"fields"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	patchMap := in.Patch
	if len(patchMap) == 0 {
		patchMap = in.Fields
	}
	if len(in.IDs) == 0 || len(patchMap) == 0 {
		return badRequest("Select issues and at least one change")
	}
	u, _ := s.requireUser(r)
	updated := 0
	for _, id := range in.IDs {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		if _, err := s.Store.UpdateIssue(r.Context(), id, store.IssuePatch(patchMap)); err != nil {
			continue
		}
		updated++
	}
	s.Store.LogActivity(r.Context(), nil, u, "issues.bulk_updated", map[string]any{"count": updated, "fields": patchMap})
	return s.ok(w, map[string]any{"updated": updated})
}

func (s *Server) bulkComplete(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	ids, err := bulkIDs(r)
	if err != nil {
		return err
	}
	cols, _ := s.Store.Columns(r.Context(), p.ID)
	doneID := 0
	for _, c := range cols {
		if c.StateType == "completed" {
			doneID = c.ID
			break
		}
	}
	if doneID == 0 {
		return badRequest("This project has no completed state")
	}
	n := 0
	for _, id := range ids {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		if err := s.Store.SetIssueColumn(r.Context(), id, doneID, x.Position); err == nil {
			n++
		}
	}
	return s.ok(w, map[string]any{"completed": n})
}

func (s *Server) bulkLabels(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		IDs      []int `json:"ids"`
		LabelIDs []int `json:"labelIds"`
		Add      []int `json:"add"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	add := in.LabelIDs
	if len(add) == 0 {
		add = in.Add
	}
	n := 0
	for _, id := range in.IDs {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		merged := map[int]bool{}
		for _, l := range x.LabelIDs {
			merged[l] = true
		}
		for _, l := range add {
			merged[l] = true
		}
		out := make([]int, 0, len(merged))
		for l := range merged {
			out = append(out, l)
		}
		if err := s.Store.SetIssueLabels(r.Context(), id, out); err == nil {
			n++
		}
	}
	return s.ok(w, map[string]any{"updated": n})
}

func (s *Server) bulkArchive(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	ids, err := bulkIDs(r)
	if err != nil {
		return err
	}
	restore := queryBool(r, "restore") || r.URL.Query().Get("mode") == "restore"
	n := 0
	for _, id := range ids {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		if err := s.Store.ArchiveIssue(r.Context(), id, !restore); err == nil {
			n++
		}
	}
	return s.ok(w, map[string]any{"archived": n})
}

func (s *Server) bulkDelete(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	ids, err := bulkIDs(r)
	if err != nil {
		return err
	}
	n := 0
	for _, id := range ids {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		if err := s.Store.DeleteIssue(r.Context(), id); err == nil {
			n++
		}
	}
	return s.ok(w, map[string]any{"deleted": n})
}

func (s *Server) moveSubtasks(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in struct {
		IDs      []int `json:"ids"`
		ParentID *int  `json:"parentId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	n := 0
	for _, id := range in.IDs {
		x, err := s.Store.IssueByID(r.Context(), id)
		if err != nil || x.ProjectID != p.ID {
			continue
		}
		if _, err := s.Store.UpdateIssue(r.Context(), id, store.IssuePatch{"parent_id": store.NullInt(in.ParentID)}); err == nil {
			n++
		}
	}
	return s.ok(w, map[string]any{"moved": n})
}

func (s *Server) getIssue(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	feed, _ := s.Store.IssueFeed(r.Context(), x.ID, 100)
	subtasks, _ := s.Store.Subtasks(r.Context(), x.ID)
	checklists, _ := s.Store.Checklists(r.Context(), x.ID)
	fields, _ := s.Store.IssueFieldValues(r.Context(), x.ID)
	attachments, _ := s.Store.Attachments(r.Context(), x.ID)
	links, _ := s.Store.IssueLinks(r.Context(), x.ID)
	timeline, _ := s.Store.IssueTimeline(r.Context(), x.ID)
	columns, _ := s.Store.Columns(r.Context(), p.ID)
	watchers, _ := s.Store.Watchers(r.Context(), x.ID)
	return s.ok(w, map[string]any{"issue": x, "project": p, "feed": feed, "subtasks": subtasks,
		"checklists": checklists, "fields": fields, "attachments": attachments, "links": links,
		"timeline": timeline, "columns": columns, "watchers": watchers,
		"favorite": s.Store.IsFavorite(r.Context(), x.ID, u.ID), "watching": s.Store.IsWatching(r.Context(), x.ID, u.ID)})
}

// ---------------- attachments ----------------

func (s *Server) listAttachments(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	atts, err := s.Store.Attachments(r.Context(), x.ID)
	if err != nil {
		return err
	}
	return s.ok(w, atts)
}

const maxAttachment = 25 << 20

func (s *Server) uploadAttachment(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	if err := r.ParseMultipartForm(maxAttachment); err != nil {
		return badRequest("Upload a file up to 25 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("Choose a file to upload")
	}
	defer file.Close()
	key, size, err := s.Storage.Save(file, header.Filename)
	if err != nil {
		return err
	}
	ct := header.Header.Get("Content-Type")
	if ct == "" {
		ct = "application/octet-stream"
	}
	att, err := s.Store.CreateAttachment(r.Context(), x.ID, key, header.Filename, ct, size, "")
	if err != nil {
		return err
	}
	return s.created(w, att)
}

func (s *Server) importAttachment(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		URL      string `json:"url"`
		Filename string `json:"filename"`
		Data     string `json:"data"`
		Base64   string `json:"base64"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.URL != "" {
		att, err := s.importFromURL(r, x.ID, in.URL, in.Filename)
		if err != nil {
			return err
		}
		return s.created(w, att)
	}
	data := in.Data
	if data == "" {
		data = in.Base64
	}
	if data == "" {
		return badRequest("Provide a URL or base64 data")
	}
	if i := strings.Index(data, ","); strings.HasPrefix(data, "data:") && i > 0 {
		data = data[i+1:]
	}
	raw, err := decodeBase64(data)
	if err != nil {
		return badRequest("Invalid base64 data")
	}
	name := in.Filename
	if name == "" {
		name = "attachment"
	}
	key, size, err := s.Storage.Save(strings.NewReader(string(raw)), name)
	if err != nil {
		return err
	}
	att, err := s.Store.CreateAttachment(r.Context(), x.ID, key, name, guessContentType(name), size, "")
	if err != nil {
		return err
	}
	return s.created(w, att)
}

func (s *Server) deleteAttachmentRow(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "attachmentId")
	if err != nil {
		return err
	}
	key, err := s.Store.DeleteAttachment(r.Context(), id, x.ID)
	if err != nil {
		return notFound("Attachment not found")
	}
	_ = s.Storage.Delete(key)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) issueImages(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	atts, err := s.Store.Attachments(r.Context(), x.ID)
	if err != nil {
		return err
	}
	out := []store.Attachment{}
	for _, a := range atts {
		if strings.HasPrefix(a.ContentType, "image/") {
			out = append(out, a)
		}
	}
	return s.ok(w, out)
}

// ---------------- sharing ----------------

func (s *Server) shareIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		ExpiresInDays int  `json:"expiresInDays"`
		Extended      bool `json:"extended"`
	}
	_ = decodeJSON(r, &in)
	token := randomToken(24)
	var expires *time.Time
	if in.ExpiresInDays > 0 {
		t := time.Now().Add(time.Duration(in.ExpiresInDays) * 24 * time.Hour)
		expires = &t
	}
	if err := s.Store.ShareIssue(r.Context(), x.ID, &token, in.Extended, expires); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": token, "url": "/share/issue/" + token})
}

func (s *Server) unshareIssue(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	if err := s.Store.ShareIssue(r.Context(), x.ID, nil, false, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) notifyMention(r *http.Request, p *store.Project, x *store.IssueWithMeta, userID string, actor *store.User) {
	if userID == actor.ID {
		return
	}
	s.Store.CreateNotification(r.Context(), userID, &p.ID, &x.ID, "issue.assigned", actor)
}

func (s *Server) notifyMentions(r *http.Request, p *store.Project, x *store.IssueWithMeta, body string, actor *store.User) {
	for _, id := range s.mentionUsers(r.Context(), body) {
		if id == actor.ID {
			continue
		}
		s.Store.CreateNotification(r.Context(), id, &p.ID, &x.ID, "issue.mentioned", actor)
	}
}

func randomToken(n int) string {
	return tokenURL(n)
}

func guessContentType(name string) string {
	lower := strings.ToLower(name)
	switch {
	case strings.HasSuffix(lower, ".png"):
		return "image/png"
	case strings.HasSuffix(lower, ".jpg"), strings.HasSuffix(lower, ".jpeg"):
		return "image/jpeg"
	case strings.HasSuffix(lower, ".gif"):
		return "image/gif"
	case strings.HasSuffix(lower, ".webp"):
		return "image/webp"
	case strings.HasSuffix(lower, ".svg"):
		return "image/svg+xml"
	case strings.HasSuffix(lower, ".pdf"):
		return "application/pdf"
	case strings.HasSuffix(lower, ".json"):
		return "application/json"
	case strings.HasSuffix(lower, ".md"):
		return "text/markdown"
	case strings.HasSuffix(lower, ".txt"):
		return "text/plain"
	}
	return "application/octet-stream"
}

func (s *Server) startIssueRun(w http.ResponseWriter, r *http.Request) error {
	x, p, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		AgentID int    `json:"agentId"`
		Prompt  string `json:"prompt"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	agent, err := s.Store.AgentByID(r.Context(), in.AgentID)
	if err != nil {
		return notFound("Agent not found")
	}
	prompt := in.Prompt
	if prompt == "" {
		prompt = "Work on " + x.Key + ": " + x.Title
	}
	run := &store.AgentRun{AgentID: agent.ID, ProjectID: p.ID, IssueID: &x.ID, Trigger: "manual",
		Prompt: prompt, RequestedBy: &u.ID}
	if err := s.Store.EnqueueRun(r.Context(), run); err != nil {
		return err
	}
	return s.created(w, run)
}

var _ = fmt.Sprint
var _ = json.Marshal
