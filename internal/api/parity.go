package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/neurorune/itsaplan/internal/store"
)

// registerParity adds the remaining upstream route aliases that do not fit the
// project-scoped handler families.
func (s *Server) registerParity(mux *http.ServeMux) {
	// Saved issue actions can be addressed without the project prefix.
	mux.HandleFunc("PATCH /actions/{actionId}", s.h(s.updateGlobalAction))
	mux.HandleFunc("DELETE /actions/{actionId}", s.h(s.deleteGlobalAction))

	// Attachments can be removed by public id.
	mux.HandleFunc("DELETE /attachments/{publicId}", s.h(s.deleteAttachmentByPublicID))

	// Saved views: ordering and the tab row.
	mux.HandleFunc("PUT /projects/{projectRef}/views/reorder", s.h(s.reorderViews))
	mux.HandleFunc("POST /projects/{projectRef}/views/reorder", s.h(s.reorderViews))
	mux.HandleFunc("GET /projects/{projectRef}/views/tab-row", s.h(s.getViewTabRow))
	mux.HandleFunc("PUT /projects/{projectRef}/views/tab-row", s.h(s.saveViewTabRow))
	mux.HandleFunc("DELETE /projects/{projectRef}/views/tab-row", s.h(s.deleteViewTabRow))

	// Workflow helpers.
	mux.HandleFunc("PUT /projects/{projectRef}/columns/reorder", s.h(s.reorderColumns))
	mux.HandleFunc("GET /projects/{projectRef}/columns/{columnId}/issue-count", s.h(s.columnIssueCount))

	// Document helpers.
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/mention-candidates", s.h(s.projectMentionCandidates))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/assets/from-chat", s.h(s.documentAssetFromChat))

	// Checklist ordering.
	mux.HandleFunc("PUT /issues/{issueId}/checklists/reorder", s.h(s.reorderIssueChecklists))
	mux.HandleFunc("PUT /checklists/{checklistId}/items/reorder", s.h(s.reorderChecklistItems))

	// Agent skill references are stored inside the skill's files JSON.
	mux.HandleFunc("GET /teams/{teamId}/agent-skills/{skillId}/references/content", s.h(s.skillReferenceContent))
	mux.HandleFunc("POST /teams/{teamId}/agent-skills/{skillId}/references", s.h(s.addSkillReference))
	mux.HandleFunc("PATCH /teams/{teamId}/agent-skills/{skillId}/references/content", s.h(s.updateSkillReference))
	mux.HandleFunc("DELETE /teams/{teamId}/agent-skills/{skillId}/references", s.h(s.deleteSkillReference))
	mux.HandleFunc("POST /teams/{teamId}/agent-skills/github/discover", s.h(s.discoverGithubSkills))

	// Template publisher cleanup.
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/template-publisher", s.h(s.deleteTemplatePublisher))
}

func (s *Server) updateGlobalAction(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	id, err := pathInt(r, "actionId")
	if err != nil {
		return err
	}
	projectID, err := s.Store.IssueActionProjectID(r.Context(), id)
	if err != nil {
		return notFound("Action not found")
	}
	if _, _, _, err := s.projectByID(r, projectID); err != nil {
		return err
	}
	var in struct {
		Name  string         `json:"name"`
		Icon  *string        `json:"icon"`
		Patch map[string]any `json:"patch"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.UpdateIssueAction(r.Context(), id, projectID, in.Name, in.Icon, in.Patch); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteGlobalAction(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	id, err := pathInt(r, "actionId")
	if err != nil {
		return err
	}
	projectID, err := s.Store.IssueActionProjectID(r.Context(), id)
	if err != nil {
		return notFound("Action not found")
	}
	if _, _, _, err := s.projectByID(r, projectID); err != nil {
		return err
	}
	if err := s.Store.DeleteIssueAction(r.Context(), id, projectID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) deleteAttachmentByPublicID(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.requireUser(r); err != nil {
		return err
	}
	publicID := r.PathValue("publicId")
	a, _, err := s.Store.AttachmentByPublicID(r.Context(), publicID)
	if err != nil {
		return notFound("Attachment not found")
	}
	x, err := s.Store.IssueByID(r.Context(), a.IssueID)
	if err != nil {
		return notFound("Attachment not found")
	}
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return err
	}
	key, err := s.Store.DeleteAttachmentByPublicID(r.Context(), publicID)
	if err != nil {
		return notFound("Attachment not found")
	}
	_ = s.Storage.Delete(key)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) reorderViews(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		OrderedIDs []int `json:"orderedIds"`
		IDs        []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	ids := in.OrderedIDs
	if len(ids) == 0 {
		ids = in.IDs
	}
	for i, id := range ids {
		v, err := s.Store.ViewByID(r.Context(), id)
		if err != nil || v.ProjectID != p.ID {
			continue
		}
		v.Position = float64(i * 1000)
		if err := s.Store.UpdateView(r.Context(), v); err != nil {
			return err
		}
	}
	views, _ := s.Store.Views(r.Context(), p.ID, u.ID)
	return s.ok(w, views)
}

func (s *Server) viewTabRowKey(r *http.Request, p *store.Project) string {
	u, _ := s.requireUser(r)
	return "tabrow:" + strconv.Itoa(p.ID) + ":" + u.ID
}

func (s *Server) getViewTabRow(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	raw, _ := s.Store.Setting(r.Context(), s.viewTabRowKey(r, p))
	out := map[string]any{}
	if raw != nil {
		_ = json.Unmarshal(raw, &out)
	}
	return s.ok(w, out)
}

func (s *Server) saveViewTabRow(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	var in any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetSetting(r.Context(), s.viewTabRowKey(r, p), in); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) deleteViewTabRow(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	if err := s.Store.SetSetting(r.Context(), s.viewTabRowKey(r, p), map[string]any{}); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) columnIssueCount(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	id, err := pathInt(r, "columnId")
	if err != nil {
		return err
	}
	c, err := s.Store.ColumnByID(r.Context(), id)
	if err != nil || c.ProjectID != p.ID {
		return notFound("Column not found")
	}
	count, err := s.Store.ColumnIssueCount(r.Context(), id)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"count": count})
}

func (s *Server) documentAssetFromChat(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	var in struct {
		PublicID    string `json:"publicId"`
		ChatAssetID string `json:"chatAttachmentId"`
	}
	_ = decodeJSON(r, &in)
	if in.PublicID == "" {
		in.PublicID = in.ChatAssetID
	}
	if in.PublicID == "" {
		return badRequest("publicId is required")
	}
	a, key, err := s.Store.ChatAttachmentByPublicID(r.Context(), in.PublicID)
	if err != nil {
		return notFound("Chat attachment not found")
	}
	docID, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	asset, err := s.Store.CreateDocumentAsset(r.Context(), docID, u.ID, key, a.Filename, a.ContentType, a.SizeBytes)
	if err != nil {
		return err
	}
	return s.created(w, asset)
}

func (s *Server) reorderIssueChecklists(w http.ResponseWriter, r *http.Request) error {
	x, _, err := s.resolveIssue(r)
	if err != nil {
		return err
	}
	var in struct {
		OrderedIDs []int `json:"orderedIds"`
		IDs        []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	ids := in.OrderedIDs
	if len(ids) == 0 {
		ids = in.IDs
	}
	if err := s.Store.ReorderChecklists(r.Context(), x.ID, ids); err != nil {
		return err
	}
	list, _ := s.Store.Checklists(r.Context(), x.ID)
	return s.ok(w, list)
}

func (s *Server) reorderChecklistItems(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "checklistId")
	if err != nil {
		return err
	}
	issueID, err := s.Store.ChecklistIssueID(r.Context(), id)
	if err != nil {
		return notFound("Checklist not found")
	}
	x, err := s.Store.IssueByID(r.Context(), issueID)
	if err != nil {
		return notFound("Checklist not found")
	}
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return err
	}
	var in struct {
		OrderedIDs []int `json:"orderedIds"`
		IDs        []int `json:"ids"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	ids := in.OrderedIDs
	if len(ids) == 0 {
		ids = in.IDs
	}
	if err := s.Store.ReorderChecklistItems(r.Context(), id, ids); err != nil {
		return err
	}
	items, _ := s.Store.ChecklistItems(r.Context(), id)
	return s.ok(w, items)
}

func skillFiles(v any) []any {
	if list, ok := v.([]any); ok {
		return list
	}
	return []any{}
}

func (s *Server) skillForTeam(r *http.Request) (map[string]any, *store.Team, error) {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return nil, nil, err
	}
	team, _, err := s.team(r, teamID)
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "skillId")
	if err != nil {
		return nil, nil, err
	}
	skill, err := s.Store.SkillByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Skill not found")
	}
	if owner, ok := skill["teamId"].(int); !ok || owner != team.ID {
		return nil, nil, notFound("Skill not found")
	}
	return skill, team, nil
}

func (s *Server) saveSkillFiles(r *http.Request, skill map[string]any, files []any) error {
	id, _ := skill["id"].(int)
	name, _ := skill["name"].(string)
	desc, _ := skill["description"].(string)
	source, _ := skill["source"].(string)
	url := ""
	if v, ok := skill["sourceUrl"].(string); ok {
		url = v
	}
	return s.Store.UpdateSkill(r.Context(), id, name, desc, source, url, files)
}

func (s *Server) skillReferenceContent(w http.ResponseWriter, r *http.Request) error {
	skill, _, err := s.skillForTeam(r)
	if err != nil {
		return err
	}
	files := skillFiles(skill["files"])
	want := r.URL.Query().Get("name")
	if want == "" {
		want = r.URL.Query().Get("path")
	}
	if want == "" {
		return s.ok(w, map[string]any{"files": files})
	}
	for _, f := range files {
		m, ok := f.(map[string]any)
		if !ok {
			continue
		}
		if m["name"] == want || m["path"] == want {
			return s.ok(w, m)
		}
	}
	return notFound("Reference not found")
}

func (s *Server) addSkillReference(w http.ResponseWriter, r *http.Request) error {
	skill, _, err := s.skillForTeam(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in["name"] == nil && in["path"] != nil {
		in["name"] = in["path"]
	}
	files := append(skillFiles(skill["files"]), in)
	if err := s.saveSkillFiles(r, skill, files); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateSkillReference(w http.ResponseWriter, r *http.Request) error {
	skill, _, err := s.skillForTeam(r)
	if err != nil {
		return err
	}
	var in map[string]any
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	want, _ := in["name"].(string)
	if want == "" {
		want, _ = in["path"].(string)
	}
	files := skillFiles(skill["files"])
	for i, f := range files {
		m, ok := f.(map[string]any)
		if !ok {
			continue
		}
		if m["name"] == want || m["path"] == want {
			for k, v := range in {
				m[k] = v
			}
			files[i] = m
			break
		}
	}
	if err := s.saveSkillFiles(r, skill, files); err != nil {
		return err
	}
	return s.ok(w, in)
}

func (s *Server) deleteSkillReference(w http.ResponseWriter, r *http.Request) error {
	skill, _, err := s.skillForTeam(r)
	if err != nil {
		return err
	}
	want := r.URL.Query().Get("name")
	if want == "" {
		want = r.URL.Query().Get("path")
	}
	files := skillFiles(skill["files"])
	out := files[:0]
	for _, f := range files {
		m, ok := f.(map[string]any)
		if ok && (m["name"] == want || m["path"] == want) {
			continue
		}
		out = append(out, f)
	}
	if err := s.saveSkillFiles(r, skill, out); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) discoverGithubSkills(w http.ResponseWriter, r *http.Request) error {
	teamID, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	if _, _, err := s.team(r, teamID); err != nil {
		return err
	}
	var in struct {
		Repo string `json:"repo"`
		URL  string `json:"url"`
	}
	_ = decodeJSON(r, &in)
	repo := strings.TrimSpace(in.Repo)
	if repo == "" {
		repo = strings.TrimSpace(in.URL)
	}
	return s.ok(w, map[string]any{"repo": repo, "skills": []any{}})
}

func (s *Server) deleteTemplatePublisher(w http.ResponseWriter, r *http.Request) error {
	ws, err := s.pathWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.requireWorkspaceManager(r, ws); err != nil {
		return err
	}
	if err := s.Store.SetSetting(r.Context(), "template-publisher:"+strconv.Itoa(ws.ID), map[string]any{}); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}
