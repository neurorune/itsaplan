package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/security"
	"github.com/neurorune/itsaplan/internal/store"
)

type jsonOpt[T any] struct {
	Set   bool
	Value *T
}

func (o *jsonOpt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	if string(b) == "null" {
		o.Value = nil
		return nil
	}
	var v T
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	o.Value = &v
	return nil
}

func randomUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

func containsString(list []string, needle string) bool {
	for _, v := range list {
		if v == needle {
			return true
		}
	}
	return false
}

func (s *Server) registerDocuments(mux *http.ServeMux) {
	// Cross-project and project-scoped docs list/create.
	mux.HandleFunc("GET /projects/documents", s.h(s.listDocsAcrossProjects))
	mux.HandleFunc("GET /projects/documents/search", s.h(s.searchDocsAcrossProjects))
	mux.HandleFunc("GET /projects/{projectRef}/documents", s.h(s.listProjectDocuments))
	mux.HandleFunc("POST /projects/{projectRef}/documents", s.h(s.createProjectDocument))
	mux.HandleFunc("GET /projects/{projectRef}/documents/for-you", s.h(s.projectDocumentsForYou))
	mux.HandleFunc("GET /projects/{projectRef}/documents/linkable", s.h(s.projectLinkableDocuments))
	mux.HandleFunc("GET /projects/{projectRef}/document-links/issue/{issueId}", s.h(s.projectDocumentsForIssue))
	mux.HandleFunc("GET /projects/{projectRef}/document-links/initiative/{initiativeId}", s.h(s.projectDocumentsForInitiative))

	// Project-scoped aliases for document detail routes. The web app addresses
	// documents through their project; the handlers below re-check access by
	// document id, so the projectRef is only part of the URL.
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}", s.h(s.getDocumentGlobal))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}", s.h(s.updateDocumentGlobal))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}", s.h(s.deleteDocumentGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets", s.h(s.listDocumentAssetsGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/assets", s.h(s.uploadDocumentAssetGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/assets/import", s.h(s.importDocumentAssetGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets/{publicId}/view", s.h(s.viewDocumentAssetGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets/{publicId}/raw", s.h(s.rawDocumentAssetGlobal))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/assets/{publicId}", s.h(s.deleteDocumentAssetGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/export", s.h(s.exportDocumentGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/revisions", s.h(s.documentRevisionsGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/revisions/{revisionId}", s.h(s.documentRevisionGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/revisions/{revisionId}/restore", s.h(s.restoreDocumentRevisionGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/initiatives", s.h(s.documentInitiativesGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/initiatives", s.h(s.linkDocumentInitiativeGlobal))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/initiatives/{initiativeId}", s.h(s.unlinkDocumentInitiativeGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/issues", s.h(s.documentIssuesGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/issues", s.h(s.linkDocumentIssueGlobal))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/issues/{issueId}", s.h(s.unlinkDocumentIssueGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/access", s.h(s.setDocumentAccessGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/ownership", s.h(s.transferDocumentOwnershipGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/lock", s.h(s.lockDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/unlock", s.h(s.unlockDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/archive", s.h(s.archiveDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/restore", s.h(s.restoreDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/duplicate", s.h(s.duplicateDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/move", s.h(s.moveDocumentGlobal))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/preferences", s.h(s.documentPreferencesGlobal))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/pin", s.h(s.pinDocumentGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/session", s.h(s.documentSessionGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/steps", s.h(s.documentStepsGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/steps", s.h(s.saveDocumentStepsGlobal))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/comments", s.h(s.documentCommentsGlobal))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/comments", s.h(s.addDocumentCommentGlobal))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/comments/{commentId}", s.h(s.updateDocumentCommentGlobal))

	// Team and workspace Docs spaces.
	mux.HandleFunc("GET /teams/{teamId}/documents", s.h(s.listTeamDocuments))
	mux.HandleFunc("POST /teams/{teamId}/documents", s.h(s.createTeamDocument))
	mux.HandleFunc("GET /teams/{teamId}/documents/settings", s.h(s.getTeamDocumentSettings))
	mux.HandleFunc("PATCH /teams/{teamId}/documents/settings", s.h(s.updateTeamDocumentSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/documents", s.h(s.listWorkspaceDocuments))
	mux.HandleFunc("POST /workspaces/{workspaceId}/documents", s.h(s.createWorkspaceDocument))
	mux.HandleFunc("GET /workspaces/{workspaceId}/documents/settings", s.h(s.getWorkspaceDocumentSettings))
	mux.HandleFunc("PATCH /workspaces/{workspaceId}/documents/settings", s.h(s.updateWorkspaceDocumentSettings))
	mux.HandleFunc("GET /workspaces/{workspaceId}/documents/home", s.h(s.workspaceDocumentsHome))
	mux.HandleFunc("GET /workspaces/{workspaceId}/documents/search", s.h(s.workspaceDocumentsSearch))

	// Global document routes.
	mux.HandleFunc("GET /documents/{documentId}", s.h(s.getDocumentGlobal))
	mux.HandleFunc("PATCH /documents/{documentId}", s.h(s.updateDocumentGlobal))
	mux.HandleFunc("DELETE /documents/{documentId}", s.h(s.deleteDocumentGlobal))
	mux.HandleFunc("GET /documents/{documentId}/location", s.h(s.documentLocationGlobal))
	mux.HandleFunc("GET /documents/{documentId}/access-candidates", s.h(s.documentAccessCandidatesGlobal))
	mux.HandleFunc("GET /documents/{documentId}/mention-candidates", s.h(s.documentMentionCandidates))
	mux.HandleFunc("GET /documents/{documentId}/issues", s.h(s.documentIssuesGlobal))
	mux.HandleFunc("POST /documents/{documentId}/issues", s.h(s.linkDocumentIssueGlobal))
	mux.HandleFunc("DELETE /documents/{documentId}/issues/{issueId}", s.h(s.unlinkDocumentIssueGlobal))
	mux.HandleFunc("GET /documents/{documentId}/initiatives", s.h(s.documentInitiativesGlobal))
	mux.HandleFunc("POST /documents/{documentId}/initiatives", s.h(s.linkDocumentInitiativeGlobal))
	mux.HandleFunc("DELETE /documents/{documentId}/initiatives/{initiativeId}", s.h(s.unlinkDocumentInitiativeGlobal))
	mux.HandleFunc("GET /document-links/initiative/{initiativeId}", s.h(s.documentsForInitiativeGlobal))
	mux.HandleFunc("GET /documents/{documentId}/assets", s.h(s.listDocumentAssetsGlobal))
	mux.HandleFunc("POST /documents/{documentId}/assets", s.h(s.uploadDocumentAssetGlobal))
	mux.HandleFunc("POST /documents/{documentId}/assets/import", s.h(s.importDocumentAssetGlobal))
	mux.HandleFunc("POST /documents/{documentId}/assets/from-chat", s.h(s.documentAssetFromChatGlobal))
	mux.HandleFunc("GET /documents/{documentId}/assets/{publicId}/view", s.h(s.viewDocumentAssetGlobal))
	mux.HandleFunc("GET /documents/{documentId}/assets/{publicId}/raw", s.h(s.rawDocumentAssetGlobal))
	mux.HandleFunc("DELETE /documents/{documentId}/assets/{publicId}", s.h(s.deleteDocumentAssetGlobal))
	mux.HandleFunc("GET /documents/{documentId}/export", s.h(s.exportDocumentGlobal))
	mux.HandleFunc("GET /documents/{documentId}/revisions", s.h(s.documentRevisionsGlobal))
	mux.HandleFunc("GET /documents/{documentId}/revisions/{revisionId}", s.h(s.documentRevisionGlobal))
	mux.HandleFunc("POST /documents/{documentId}/revisions/{revisionId}/restore", s.h(s.restoreDocumentRevisionGlobal))
	mux.HandleFunc("POST /documents/{documentId}/access", s.h(s.setDocumentAccessGlobal))
	mux.HandleFunc("POST /documents/{documentId}/ownership", s.h(s.transferDocumentOwnershipGlobal))
	mux.HandleFunc("POST /documents/{documentId}/lock", s.h(s.lockDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/unlock", s.h(s.unlockDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/archive", s.h(s.archiveDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/restore", s.h(s.restoreDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/duplicate", s.h(s.duplicateDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/move", s.h(s.moveDocumentGlobal))
	mux.HandleFunc("PATCH /documents/{documentId}/preferences", s.h(s.documentPreferencesGlobal))
	mux.HandleFunc("PATCH /documents/{documentId}/pin", s.h(s.pinDocumentGlobal))
	mux.HandleFunc("POST /documents/{documentId}/session", s.h(s.documentSessionGlobal))
	mux.HandleFunc("GET /documents/{documentId}/steps", s.h(s.documentStepsGlobal))
	mux.HandleFunc("POST /documents/{documentId}/steps", s.h(s.saveDocumentStepsGlobal))
	mux.HandleFunc("GET /documents/{documentId}/comments", s.h(s.documentCommentsGlobal))
	mux.HandleFunc("POST /documents/{documentId}/comments", s.h(s.addDocumentCommentGlobal))
	mux.HandleFunc("PATCH /documents/{documentId}/comments/{commentId}", s.h(s.updateDocumentCommentGlobal))
	mux.HandleFunc("GET /documents/{documentId}/share", s.h(s.getDocumentShare))
	mux.HandleFunc("POST /documents/{documentId}/share", s.h(s.shareDocumentGlobal))
	mux.HandleFunc("DELETE /documents/{documentId}/share", s.h(s.unshareDocumentGlobal))

	// Public document share routes.
	mux.HandleFunc("GET /share/document/{token}", s.h(s.publicDocument))
	mux.HandleFunc("GET /share/document/{token}/documents/{documentId}", s.h(s.publicSubdocument))
	mux.HandleFunc("GET /share/document/{token}/assets/{publicId}/raw", s.h(s.publicDocumentAsset))

	// Note boards.
	mux.HandleFunc("GET /projects/note-boards", s.h(s.listNoteBoardsAcross))
	mux.HandleFunc("GET /projects/note-boards/creators/options", s.h(s.noteBoardCreators))
	mux.HandleFunc("GET /projects/note-boards/projects/options", s.h(s.noteBoardProjects))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards", s.h(s.listProjectNoteBoards))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards/access-candidates", s.h(s.noteBoardAccessCandidates))
	mux.HandleFunc("POST /projects/{projectRef}/note-boards", s.h(s.createNoteBoard))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards/{boardId}", s.h(s.getNoteBoard))
	mux.HandleFunc("PATCH /projects/{projectRef}/note-boards/{boardId}", s.h(s.updateNoteBoard))
	mux.HandleFunc("DELETE /projects/{projectRef}/note-boards/{boardId}", s.h(s.deleteNoteBoard))
}

// ---------------- document DTOs + access ----------------

func (s *Server) documentDTO(ctx context.Context, d *store.Document, full bool, userID string) map[string]any {
	var projectID, teamID, parentID any
	if d.ProjectID > 0 {
		projectID = d.ProjectID
	}
	if d.TeamID != nil {
		teamID = *d.TeamID
	}
	if d.ParentID != nil {
		parentID = *d.ParentID
	}
	meta := d.Metadata
	if meta == nil {
		meta = map[string]any{}
	}
	visibility := d.Visibility
	if visibility == "" {
		if d.IsPrivate {
			if len(d.MemberIDs) > 0 {
				visibility = "restricted"
			} else {
				visibility = "private"
			}
		} else {
			visibility = "public"
		}
	}
	doc := map[string]any{
		"id": d.ID, "workspaceId": d.WorkspaceID, "teamId": teamID, "projectId": projectID,
		"parentId": parentID, "title": d.Title, "icon": d.Icon, "cover": d.Cover,
		"coverPosition": d.CoverPosition, "metadata": meta, "fullWidth": d.FullWidth,
		"isPrivate": d.IsPrivate, "visibility": visibility, "isLocked": d.IsLocked,
		"isPinned": d.IsPinned, "pinPosition": d.PinPosition,
		"isFavorite": s.Store.DocumentIsFavorite(ctx, d.ID, userID),
		"archivedAt": d.ArchivedAt, "position": d.Position, "version": d.Version,
		"ownerUserId": d.OwnerUserID, "createdByUserId": d.CreatedByUserID,
		"updatedByUserId": d.UpdatedByUserID, "createdAt": d.CreatedAt, "updatedAt": d.UpdatedAt,
	}
	if full {
		members := d.MemberIDs
		if members == nil {
			members = []string{}
		}
		accessFromParent := false
		if d.ParentID != nil {
			if parent, err := s.Store.DocumentByID(ctx, *d.ParentID); err == nil && parent.IsPrivate {
				accessFromParent = true
			}
		}
		doc["memberIds"] = members
		doc["content"] = d.Content
		if d.ContentJSON != nil {
			doc["contentJson"] = d.ContentJSON
		} else {
			doc["contentJson"] = nil
		}
		doc["shareToken"] = d.ShareToken
		doc["shareExpiresAt"] = d.ShareExpiresAt
		doc["shareIncludeChildren"] = d.ShareIncludeChildren
		doc["shareIncludeIssues"] = d.ShareIncludeIssues
		doc["hasSubpages"] = s.Store.DocumentHasSubpages(ctx, d.ID)
		doc["accessFromParent"] = accessFromParent
	}
	return doc
}

func (s *Server) documentSummaryDTO(ctx context.Context, d *store.Document, userID string) map[string]any {
	return s.documentDTO(ctx, d, false, userID)
}

func (s *Server) documentsDTO(ctx context.Context, docs []store.Document, full bool, userID string) []map[string]any {
	out := make([]map[string]any, 0, len(docs))
	for i := range docs {
		out = append(out, s.documentDTO(ctx, &docs[i], full, userID))
	}
	return out
}

func (s *Server) docSpaceForDoc(ctx context.Context, d *store.Document) (store.DocumentSpace, error) {
	space := store.DocumentSpace{WorkspaceID: d.WorkspaceID, TeamID: d.TeamID}
	if d.ProjectID > 0 {
		pid := d.ProjectID
		space.ProjectID = &pid
		p, err := s.Store.ProjectByID(ctx, d.ProjectID)
		if err != nil {
			return space, err
		}
		t, err := s.Store.TeamByID(ctx, p.TeamID)
		if err != nil {
			return space, err
		}
		space.WorkspaceID = t.WorkspaceID
		if space.TeamID == nil {
			tid := p.TeamID
			space.TeamID = &tid
		}
	}
	return space, nil
}

func (s *Server) canAccessDocSpace(r *http.Request, u *store.User, space store.DocumentSpace) bool {
	ctx := r.Context()
	if space.ProjectID != nil && *space.ProjectID > 0 {
		p, err := s.Store.ProjectByID(ctx, *space.ProjectID)
		if err != nil {
			return false
		}
		team, err := s.Store.TeamByID(ctx, p.TeamID)
		if err != nil {
			return false
		}
		ws, err := s.Store.WorkspaceByID(ctx, team.WorkspaceID)
		if err != nil {
			return false
		}
		return s.canAccessProject(r, u, p, team, ws)
	}
	if space.ProjectID == nil && space.TeamID != nil && *space.TeamID > 0 {
		team, err := s.Store.TeamByID(ctx, *space.TeamID)
		if err != nil {
			return false
		}
		ws, err := s.Store.WorkspaceByID(ctx, team.WorkspaceID)
		if err != nil {
			return false
		}
		if !s.Store.IsWorkspaceManager(ctx, ws.ID, u.ID) && s.Store.TeamRole(ctx, team.ID, u.ID) == "" {
			return false
		}
		return true
	}
	ws, err := s.Store.WorkspaceByID(ctx, space.WorkspaceID)
	if err != nil {
		return false
	}
	return s.canAccessWorkspace(r, u, ws)
}

func (s *Server) canManageDocSpace(r *http.Request, u *store.User, space store.DocumentSpace) bool {
	ctx := r.Context()
	if space.ProjectID != nil && *space.ProjectID > 0 {
		p, err := s.Store.ProjectByID(ctx, *space.ProjectID)
		if err != nil {
			return false
		}
		team, err := s.Store.TeamByID(ctx, p.TeamID)
		if err != nil {
			return false
		}
		ws, err := s.Store.WorkspaceByID(ctx, team.WorkspaceID)
		if err != nil {
			return false
		}
		if s.Store.IsWorkspaceManager(ctx, ws.ID, u.ID) || s.Store.TeamRole(ctx, team.ID, u.ID) == "admin" || s.Store.TeamRole(ctx, team.ID, u.ID) == "owner" {
			return true
		}
		return s.Store.ProjectRole(ctx, p.ID, u.ID) == "admin" || s.Store.ProjectRole(ctx, p.ID, u.ID) == "owner"
	}
	if space.TeamID != nil && *space.TeamID > 0 {
		return s.canManageTeam(r, u, &store.Team{ID: *space.TeamID, WorkspaceID: space.WorkspaceID})
	}
	return s.Store.IsWorkspaceManager(ctx, space.WorkspaceID, u.ID)
}

func (s *Server) loadDocumentForUser(r *http.Request, id int) (*store.Document, *store.User, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	d, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return nil, nil, notFound("Document not found")
	}
	space, err := s.docSpaceForDoc(r.Context(), d)
	if err != nil {
		return nil, nil, notFound("Document not found")
	}
	if !s.canAccessDocSpace(r, u, space) {
		return nil, nil, notFound("Document not found")
	}
	if d.IsPrivate {
		members := d.MemberIDs
		if members == nil {
			members, _ = s.Store.DocumentMemberIDs(r.Context(), d.ID)
		}
		isOwner := d.OwnerUserID != nil && *d.OwnerUserID == u.ID
		if !isOwner && !containsString(members, u.ID) {
			return nil, nil, notFound("Document not found")
		}
	}
	return d, u, nil
}

// ---------------- spaces + lists ----------------

func (s *Server) spaceFromProject(r *http.Request, ref string) (store.DocumentSpace, error) {
	p, _, ws, err := s.project(r, ref)
	if err != nil {
		return store.DocumentSpace{}, err
	}
	tid := p.TeamID
	pid := p.ID
	return store.DocumentSpace{WorkspaceID: ws.ID, TeamID: &tid, ProjectID: &pid}, nil
}

func (s *Server) spaceFromTeam(r *http.Request, teamID int) (store.DocumentSpace, error) {
	t, ws, err := s.team(r, teamID)
	if err != nil {
		return store.DocumentSpace{}, err
	}
	tid := t.ID
	return store.DocumentSpace{WorkspaceID: ws.ID, TeamID: &tid}, nil
}

func (s *Server) spaceFromWorkspace(r *http.Request, workspaceID int) (store.DocumentSpace, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return store.DocumentSpace{}, err
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), workspaceID)
	if err != nil {
		return store.DocumentSpace{}, notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return store.DocumentSpace{}, notFound("Workspace not found")
	}
	return store.DocumentSpace{WorkspaceID: ws.ID}, nil
}

func (s *Server) listDocsInSpace(w http.ResponseWriter, r *http.Request, space store.DocumentSpace) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	docs, err := s.Store.DocumentsInSpace(r.Context(), space, u.ID, queryBool(r, "archived"), strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		return err
	}
	return s.ok(w, s.documentsDTO(r.Context(), docs, false, u.ID))
}

func (s *Server) listProjectDocuments(w http.ResponseWriter, r *http.Request) error {
	space, err := s.spaceFromProject(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	return s.listDocsInSpace(w, r, space)
}

func (s *Server) listTeamDocuments(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromTeam(r, id)
	if err != nil {
		return err
	}
	return s.listDocsInSpace(w, r, space)
}

func (s *Server) listWorkspaceDocuments(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromWorkspace(r, id)
	if err != nil {
		return err
	}
	return s.listDocsInSpace(w, r, space)
}

func decodeDocumentInput(r *http.Request) (store.Document, error) {
	var in struct {
		Title         *string                 `json:"title"`
		Content       *string                 `json:"content"`
		ContentJSON   jsonOpt[map[string]any] `json:"contentJson"`
		Icon          jsonOpt[string]         `json:"icon"`
		Cover         jsonOpt[string]         `json:"cover"`
		CoverPosition *int                    `json:"coverPosition"`
		Metadata      map[string]any          `json:"metadata"`
		FullWidth     *bool                   `json:"fullWidth"`
		IsPrivate     *bool                   `json:"isPrivate"`
		ParentID      jsonOpt[int]            `json:"parentId"`
		Position      *float64                `json:"position"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return store.Document{}, err
	}
	d := store.Document{Title: "Untitled"}
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		d.Title = strings.TrimSpace(*in.Title)
	}
	if in.Content != nil {
		d.Content = *in.Content
	}
	if in.ContentJSON.Set && in.ContentJSON.Value != nil {
		d.ContentJSON = *in.ContentJSON.Value
	}
	if in.Icon.Set {
		d.Icon = in.Icon.Value
	}
	if in.Cover.Set {
		d.Cover = in.Cover.Value
	}
	if in.CoverPosition != nil {
		d.CoverPosition = *in.CoverPosition
	}
	if in.Metadata != nil {
		d.Metadata = in.Metadata
	}
	if in.FullWidth != nil {
		d.FullWidth = *in.FullWidth
	}
	if in.IsPrivate != nil {
		d.IsPrivate = *in.IsPrivate
	}
	if in.ParentID.Set && in.ParentID.Value != nil {
		v := *in.ParentID.Value
		d.ParentID = &v
	}
	if in.Position != nil {
		d.Position = *in.Position
	}
	return d, nil
}

func (s *Server) createDocumentInSpace(w http.ResponseWriter, r *http.Request, space store.DocumentSpace) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	d, err := decodeDocumentInput(r)
	if err != nil {
		return err
	}
	d.WorkspaceID = space.WorkspaceID
	d.TeamID = space.TeamID
	if space.ProjectID != nil && *space.ProjectID > 0 {
		d.ProjectID = *space.ProjectID
	}
	if d.ParentID != nil {
		parent, perr := s.Store.DocumentByID(r.Context(), *d.ParentID)
		if perr != nil {
			return badRequest("Parent page not found")
		}
		parentSpace, _ := s.docSpaceForDoc(r.Context(), parent)
		if parentSpace.ProjectID != nil && space.ProjectID != nil && *parentSpace.ProjectID != *space.ProjectID {
			return badRequest("Parent page is in another Docs space")
		}
		if parentSpace.ProjectID == nil && parentSpace.TeamID != nil && (space.TeamID == nil || *parentSpace.TeamID != *space.TeamID || space.ProjectID != nil) {
			return badRequest("Parent page is in another Docs space")
		}
		if parent.IsPrivate {
			d.IsPrivate = true
		}
	}
	if err := s.Store.CreateDocument(r.Context(), &d, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.created(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) createProjectDocument(w http.ResponseWriter, r *http.Request) error {
	space, err := s.spaceFromProject(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	return s.createDocumentInSpace(w, r, space)
}

func (s *Server) createTeamDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromTeam(r, id)
	if err != nil {
		return err
	}
	return s.createDocumentInSpace(w, r, space)
}

func (s *Server) createWorkspaceDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromWorkspace(r, id)
	if err != nil {
		return err
	}
	return s.createDocumentInSpace(w, r, space)
}

func (s *Server) listDocsAcrossProjects(w http.ResponseWriter, r *http.Request) error {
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
	docs, err := s.Store.DocumentsForProjects(r.Context(), ids, queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, s.documentsDTO(r.Context(), docs, false, u.ID))
}

func (s *Server) searchDocsAcrossProjects(w http.ResponseWriter, r *http.Request) error {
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
	docs, err := s.Store.SearchDocuments(r.Context(), ids, r.URL.Query().Get("q"), queryInt(r, "limit", 20))
	if err != nil {
		return err
	}
	return s.ok(w, s.documentsDTO(r.Context(), docs, false, u.ID))
}

func (s *Server) projectDocumentsForYou(w http.ResponseWriter, r *http.Request) error {
	p, _, ws, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	items, err := s.Store.DocumentInbox(r.Context(), p.ID, u.ID)
	if err != nil {
		return err
	}
	for _, m := range items {
		if _, ok := m["threadId"]; !ok {
			m["threadId"] = m["id"]
		}
		if _, ok := m["workspaceId"]; !ok {
			m["workspaceId"] = ws.ID
		}
	}
	return s.ok(w, items)
}

func (s *Server) projectLinkableDocuments(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	space, err := s.spaceFromProject(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	seen := map[int]bool{}
	out := []store.Document{}
	spaces := []store.DocumentSpace{space}
	if space.TeamID != nil {
		tid := *space.TeamID
		spaces = append(spaces, store.DocumentSpace{WorkspaceID: space.WorkspaceID, TeamID: &tid})
	}
	spaces = append(spaces, store.DocumentSpace{WorkspaceID: space.WorkspaceID})
	for _, sp := range spaces {
		docs, _ := s.Store.DocumentsInSpace(r.Context(), sp, u.ID, false, q)
		for _, d := range docs {
			if !seen[d.ID] {
				seen[d.ID] = true
				out = append(out, d)
			}
		}
	}
	return s.ok(w, s.documentsDTO(r.Context(), out, false, u.ID))
}

func parseIDList(v string) []int {
	out := []int{}
	for _, part := range strings.Split(v, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if n, err := strconv.Atoi(part); err == nil && n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func (s *Server) workspaceSpaces(r *http.Request, ws *store.Workspace, u *store.User, projectFilter []int) ([]store.DocumentSpace, error) {
	all := s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID)
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, all)
	if err != nil {
		return nil, err
	}
	filter := map[int]bool{}
	for _, id := range projectFilter {
		filter[id] = true
	}
	spaces := []store.DocumentSpace{}
	teams, _ := s.Store.Teams(r.Context(), ws.ID, u.ID, all)
	for _, t := range teams {
		tid := t.ID
		spaces = append(spaces, store.DocumentSpace{WorkspaceID: ws.ID, TeamID: &tid})
	}
	spaces = append(spaces, store.DocumentSpace{WorkspaceID: ws.ID})
	for _, p := range projects {
		if len(filter) > 0 && !filter[p.ID] {
			continue
		}
		tid := p.TeamID
		pid := p.ID
		spaces = append(spaces, store.DocumentSpace{WorkspaceID: ws.ID, TeamID: &tid, ProjectID: &pid})
	}
	return spaces, nil
}

func (s *Server) workspaceDocumentsHome(w http.ResponseWriter, r *http.Request) error {
	wsID, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), wsID)
	if err != nil {
		return notFound("Workspace not found")
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	projectIDs := parseIDList(r.URL.Query().Get("projects"))
	spaces, err := s.workspaceSpaces(r, ws, u, projectIDs)
	if err != nil {
		return err
	}
	fullPerm := webFullPermissions()
	rights := map[string]any{"read": true, "create": true, "edit": true, "delete": true}
	out := []map[string]any{}
	for _, sp := range spaces {
		var teamID, projectID any
		if sp.TeamID != nil && sp.ProjectID == nil {
			teamID = *sp.TeamID
		}
		if sp.ProjectID != nil {
			projectID = *sp.ProjectID
		}
		docs, _ := s.Store.DocumentsInSpace(r.Context(), sp, u.ID, false, "")
		summary := s.documentsDTO(r.Context(), docs, false, u.ID)
		item := map[string]any{
			"workspaceId": sp.WorkspaceID, "teamId": teamID, "projectId": projectID,
			"rights": rights, "manage": s.canManageDocSpace(r, u, sp),
			"viewer": nil, "permissions": nil, "hasPages": len(docs) > 0,
			"documents": summary, "forYou": []any{},
		}
		if sp.ProjectID != nil {
			p, _ := s.Store.ProjectByID(r.Context(), *sp.ProjectID)
			role := "member"
			via := "member"
			if p != nil {
				pr := s.Store.ProjectRole(r.Context(), p.ID, u.ID)
				if pr == "admin" || pr == "owner" {
					role = "owner"
				}
				if pr == "" {
					via = "team"
				}
				item["projectId"] = p.ID
				item["teamId"] = p.TeamID
				item["manage"] = s.canManageDocSpace(r, u, sp)
				teamRole := ""
				if t, terr := s.Store.TeamByID(r.Context(), p.TeamID); terr == nil {
					teamRole = s.Store.TeamRole(r.Context(), t.ID, u.ID)
				}
				item["viewer"] = map[string]any{"role": role, "teamRole": teamRole, "via": via}
				item["permissions"] = fullPerm
				inbox, _ := s.Store.DocumentInbox(r.Context(), p.ID, u.ID)
				if inbox == nil {
					inbox = []map[string]any{}
				}
				item["forYou"] = inbox
			}
		}
		out = append(out, item)
	}
	return s.ok(w, out)
}

func (s *Server) workspaceDocumentsSearch(w http.ResponseWriter, r *http.Request) error {
	wsID, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	ws, err := s.Store.WorkspaceByID(r.Context(), wsID)
	if err != nil {
		return notFound("Workspace not found")
	}
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return notFound("Workspace not found")
	}
	spaces, err := s.workspaceSpaces(r, ws, u, parseIDList(r.URL.Query().Get("projects")))
	if err != nil {
		return err
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	seen := map[int]bool{}
	out := []map[string]any{}
	for _, sp := range spaces {
		docs, _ := s.Store.DocumentsInSpace(r.Context(), sp, u.ID, false, q)
		for i := range docs {
			if seen[docs[i].ID] {
				continue
			}
			seen[docs[i].ID] = true
			out = append(out, s.documentDTO(r.Context(), &docs[i], false, u.ID))
		}
	}
	return s.ok(w, out)
}

func (s *Server) spaceSettingsDTO(r *http.Request, space store.DocumentSpace) map[string]any {
	u, _ := s.requireUser(r)
	editors, editorIDs, _ := s.Store.DocumentSpaceSettings(r.Context(), space.WorkspaceID, space.TeamID)
	var users []store.User
	if space.ProjectID != nil && *space.ProjectID > 0 {
		users, _ = s.Store.DocumentAccessCandidates(r.Context(), *space.ProjectID)
	} else {
		users, _ = s.Store.SpaceEditorCandidates(r.Context(), space.WorkspaceID, space.TeamID)
	}
	people := []map[string]any{}
	for _, m := range users {
		kind := "member"
		if m.IsAgent {
			kind = "agent"
		}
		people = append(people, map[string]any{"userId": m.ID, "name": m.Name, "image": m.Image,
			"kind": kind, "canAccess": true})
	}
	manage := false
	if u != nil {
		manage = s.canManageDocSpace(r, u, space)
	}
	wsSharing := true
	if ws, err := s.Store.WorkspaceByID(r.Context(), space.WorkspaceID); err == nil {
		wsSharing = ws.SharingEnabled
	}
	return map[string]any{
		"editors": editors, "editorIds": editorIDs,
		"rights": map[string]any{"read": true, "create": true, "edit": true, "delete": true},
		"manage": manage, "sharingEnabled": wsSharing, "people": people,
	}
}

func (s *Server) updateSpaceSettings(w http.ResponseWriter, r *http.Request, space store.DocumentSpace) error {
	var in struct {
		Editors   string    `json:"editors"`
		EditorIDs *[]string `json:"editorIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Editors != "everyone" && in.Editors != "selected" {
		return badRequest("editors must be everyone or selected")
	}
	if err := s.Store.SetDocumentSpaceSettings(r.Context(), space.WorkspaceID, space.TeamID, in.Editors, in.EditorIDs); err != nil {
		return err
	}
	return s.ok(w, s.spaceSettingsDTO(r, space))
}

func (s *Server) getTeamDocumentSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromTeam(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, s.spaceSettingsDTO(r, space))
}

func (s *Server) updateTeamDocumentSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromTeam(r, id)
	if err != nil {
		return err
	}
	return s.updateSpaceSettings(w, r, space)
}

func (s *Server) getWorkspaceDocumentSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromWorkspace(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, s.spaceSettingsDTO(r, space))
}

func (s *Server) updateWorkspaceDocumentSettings(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "workspaceId")
	if err != nil {
		return err
	}
	space, err := s.spaceFromWorkspace(r, id)
	if err != nil {
		return err
	}
	return s.updateSpaceSettings(w, r, space)
}

// ---------------- global document routes ----------------

func (s *Server) getDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), d, true, u.ID))
}

func (s *Server) updateDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.ArchivedAt != nil {
		return statusErr(http.StatusConflict, "This document is archived")
	}
	if d.IsLocked {
		return statusErr(http.StatusConflict, "This document is locked")
	}
	var in struct {
		Version           *int                    `json:"version"`
		Title             *string                 `json:"title"`
		Content           *string                 `json:"content"`
		ContentJSON       jsonOpt[map[string]any] `json:"contentJson"`
		Icon              jsonOpt[string]         `json:"icon"`
		Cover             jsonOpt[string]         `json:"cover"`
		CoverPosition     *int                    `json:"coverPosition"`
		Metadata          map[string]any          `json:"metadata"`
		FullWidth         *bool                   `json:"fullWidth"`
		ParentID          jsonOpt[int]            `json:"parentId"`
		Position          *float64                `json:"position"`
		PreviousSiblingID *int                    `json:"previousSiblingId"`
		NextSiblingID     *int                    `json:"nextSiblingId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Version != nil && *in.Version > 0 && *in.Version != d.Version {
		return statusErr(http.StatusConflict, "A newer version of this document exists")
	}
	if in.Title != nil {
		if strings.TrimSpace(*in.Title) == "" {
			return badRequest("A page needs a title")
		}
		d.Title = strings.TrimSpace(*in.Title)
	}
	if in.Content != nil {
		d.Content = *in.Content
	}
	if in.ContentJSON.Set {
		if in.ContentJSON.Value == nil {
			d.ContentJSON = nil
		} else {
			d.ContentJSON = *in.ContentJSON.Value
		}
	}
	if in.Icon.Set {
		d.Icon = in.Icon.Value
	}
	if in.Cover.Set {
		d.Cover = in.Cover.Value
	}
	if in.CoverPosition != nil {
		if *in.CoverPosition < 0 {
			*in.CoverPosition = 0
		}
		if *in.CoverPosition > 100 {
			*in.CoverPosition = 100
		}
		d.CoverPosition = *in.CoverPosition
	}
	if in.Metadata != nil {
		d.Metadata = in.Metadata
	}
	if in.FullWidth != nil {
		d.FullWidth = *in.FullWidth
	}
	if in.ParentID.Set {
		if in.ParentID.Value != nil {
			if *in.ParentID.Value == d.ID {
				return badRequest("A page cannot be its own parent")
			}
			d.ParentID = in.ParentID.Value
		} else {
			d.ParentID = nil
		}
	}
	if in.Position != nil {
		d.Position = *in.Position
	}
	if err := s.Store.UpdateDocument(r.Context(), d, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) deleteDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.ArchivedAt == nil {
		return statusErr(http.StatusConflict, "Archive this document before deleting it")
	}
	if err := s.Store.DeleteDocument(r.Context(), d.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) documentLocationGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	ws, _ := s.Store.WorkspaceByID(r.Context(), d.WorkspaceID)
	wsSlug := ""
	if ws != nil {
		wsSlug = ws.Slug
	}
	var teamRef, projectRef any
	if d.TeamID != nil {
		if t, err := s.Store.TeamByID(r.Context(), *d.TeamID); err == nil {
			if t.Slug != "" {
				teamRef = t.Slug
			} else {
				teamRef = strconv.Itoa(t.ID)
			}
		}
	}
	if d.ProjectID > 0 {
		if p, err := s.Store.ProjectByID(r.Context(), d.ProjectID); err == nil {
			if teamRef != nil {
				projectRef = fmt.Sprint(teamRef) + "." + p.Key
			} else {
				projectRef = p.Key
			}
		}
	}
	var projectID, teamID any
	if d.ProjectID > 0 {
		projectID = d.ProjectID
	}
	if d.TeamID != nil && d.ProjectID == 0 {
		teamID = *d.TeamID
	}
	return s.ok(w, map[string]any{
		"workspaceId": d.WorkspaceID, "teamId": teamID, "projectId": projectID,
		"workspaceSlug": wsSlug, "teamRef": teamRef, "projectRef": projectRef,
	})
}

func (s *Server) accessCandidateList(r *http.Request, d *store.Document) []map[string]any {
	var users []store.User
	if d.ProjectID > 0 {
		users, _ = s.Store.DocumentAccessCandidates(r.Context(), d.ProjectID)
	} else {
		users, _ = s.Store.SpaceEditorCandidates(r.Context(), d.WorkspaceID, d.TeamID)
	}
	out := []map[string]any{}
	for _, m := range users {
		kind := "member"
		if m.IsAgent {
			kind = "agent"
		}
		out = append(out, map[string]any{"userId": m.ID, "name": m.Name, "image": m.Image,
			"kind": kind, "canAccess": true})
	}
	return out
}

func (s *Server) documentAccessCandidatesGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, s.accessCandidateList(r, d))
}

func (s *Server) documentMentionCandidates(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var users []store.User
	if d.ProjectID > 0 {
		users, _ = s.Store.DocumentAccessCandidates(r.Context(), d.ProjectID)
	} else {
		users, _ = s.Store.SpaceEditorCandidates(r.Context(), d.WorkspaceID, d.TeamID)
	}
	out := []map[string]any{}
	for _, m := range users {
		kind := "member"
		if m.IsAgent {
			kind = "agent"
		}
		out = append(out, map[string]any{"userId": m.ID, "name": m.Name, "username": m.Username,
			"image": m.Image, "kind": kind})
	}
	return s.ok(w, out)
}

func documentIssueLinkMap(x *store.IssueWithMeta) map[string]any {
	var archived any
	if x.ArchivedAt != nil {
		archived = *x.ArchivedAt
	}
	return map[string]any{
		"issueId": x.ID, "projectId": x.ProjectID, "sequenceNumber": x.SequenceNumber,
		"identifier": x.Key, "title": x.Title, "archived": archived,
		"createdAt": x.CreatedAt, "source": nil,
	}
}

func issueDocumentLinkMap(ctx context.Context, s *Server, d *store.Document) map[string]any {
	var projectID, teamID any
	if d.ProjectID > 0 {
		projectID = d.ProjectID
	}
	if d.TeamID != nil {
		teamID = *d.TeamID
	}
	var archived any
	if d.ArchivedAt != nil {
		archived = *d.ArchivedAt
	}
	return map[string]any{
		"documentId": d.ID, "workspaceId": d.WorkspaceID, "teamId": teamID, "projectId": projectID,
		"title": d.Title, "icon": d.Icon, "isPrivate": d.IsPrivate, "archived": archived, "createdAt": d.CreatedAt,
	}
}

func (s *Server) documentIssuesGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	linked, err := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range linked {
		out = append(out, documentIssueLinkMap(&linked[i]))
	}
	return s.ok(w, out)
}

func (s *Server) linkDocumentIssueGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		IssueID int `json:"issueId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	x, err := s.Store.IssueByID(r.Context(), in.IssueID)
	if err != nil {
		return notFound("Issue not found")
	}
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return notFound("Issue not found")
	}
	if err := s.Store.LinkDocumentIssue(r.Context(), d.ID, x.ID); err != nil {
		return err
	}
	return s.created(w, documentIssueLinkMap(x))
}

func (s *Server) unlinkDocumentIssueGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	issueID, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	if err := s.Store.UnlinkDocumentIssue(r.Context(), d.ID, issueID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) projectDocumentsForIssue(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	issueID, err := pathInt(r, "issueId")
	if err != nil {
		return err
	}
	docs, err := s.Store.DocumentsForIssue(r.Context(), issueID)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range docs {
		out = append(out, issueDocumentLinkMap(r.Context(), s, &docs[i]))
	}
	return s.ok(w, out)
}

func (s *Server) projectDocumentsForInitiative(w http.ResponseWriter, r *http.Request) error {
	if _, _, _, err := s.project(r, r.PathValue("projectRef")); err != nil {
		return err
	}
	id, err := pathInt(r, "initiativeId")
	if err != nil {
		return err
	}
	docs, err := s.Store.DocumentsForInitiative(r.Context(), id)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range docs {
		out = append(out, issueDocumentLinkMap(r.Context(), s, &docs[i]))
	}
	return s.ok(w, out)
}

func (s *Server) documentsForInitiativeGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "initiativeId")
	if err != nil {
		return err
	}
	init, err := s.Store.InitiativeByID(r.Context(), id)
	if err != nil {
		return notFound("Initiative not found")
	}
	if _, _, _, err := s.projectByID(r, init.ProjectID); err != nil {
		return notFound("Initiative not found")
	}
	docs, err := s.Store.DocumentsForInitiative(r.Context(), id)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range docs {
		m := issueDocumentLinkMap(r.Context(), s, &docs[i])
		if docs[i].ProjectID > 0 {
			if p, err := s.Store.ProjectByID(r.Context(), docs[i].ProjectID); err == nil {
				m["projectRef"] = p.Key
			} else {
				m["projectRef"] = nil
			}
		} else {
			m["projectRef"] = nil
		}
		out = append(out, m)
	}
	return s.ok(w, out)
}

func (s *Server) documentInitiativesGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	items, err := s.Store.LinkedDocumentInitiatives(r.Context(), d.ID)
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for _, it := range items {
		out = append(out, map[string]any{"initiativeId": it.ID, "title": it.Title, "createdAt": it.CreatedAt})
	}
	return s.ok(w, out)
}

func (s *Server) linkDocumentInitiativeGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		InitiativeID int `json:"initiativeId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	x, err := s.Store.InitiativeByID(r.Context(), in.InitiativeID)
	if err != nil {
		return notFound("Initiative not found")
	}
	if _, _, _, err := s.projectByID(r, x.ProjectID); err != nil {
		return notFound("Initiative not found")
	}
	if err := s.Store.LinkDocumentInitiative(r.Context(), d.ID, x.ID); err != nil {
		return err
	}
	return s.created(w, issueDocumentLinkMap(r.Context(), s, d))
}

func (s *Server) unlinkDocumentInitiativeGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	initID, err := pathInt(r, "initiativeId")
	if err != nil {
		return err
	}
	if err := s.Store.UnlinkDocumentInitiative(r.Context(), d.ID, initID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- assets ----------------

func (s *Server) listDocumentAssetsGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	assets, err := s.Store.DocumentAssets(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, assets)
}

func (s *Server) uploadDocumentAssetGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.IsLocked || d.ArchivedAt != nil {
		return statusErr(http.StatusConflict, "This document is read-only")
	}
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
	asset, err := s.Store.CreateDocumentAsset(r.Context(), d.ID, u.ID, key, header.Filename, ct, size)
	if err != nil {
		return err
	}
	return s.created(w, asset)
}

func (s *Server) importDocumentAssetGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		URL           string `json:"url"`
		ContentBase64 string `json:"contentBase64"`
		Data          string `json:"data"`
		Base64        string `json:"base64"`
		Filename      string `json:"filename"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	var asset *store.DocumentAsset
	if in.URL != "" {
		opts := security.OutboundOptions{AllowHTTP: true, AllowedHosts: s.Cfg.SSRFAllowedHosts}
		target, _, err := security.ValidateOutboundURL(r.Context(), in.URL, opts)
		if err != nil {
			return badRequest("That URL is not allowed")
		}
		client := &http.Client{
			Timeout:   30 * time.Second,
			Transport: &http.Transport{DialContext: security.NewSafeDialer(s.Cfg.SSRFAllowedHosts, false)},
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 3 {
					return fmt.Errorf("too many redirects")
				}
				_, _, err := security.ValidateOutboundURL(req.Context(), req.URL.String(), opts)
				return err
			},
		}
		resp, err := client.Get(target.String())
		if err != nil {
			return badRequest("Could not download that file")
		}
		defer resp.Body.Close()
		name := in.Filename
		if name == "" {
			name = filenameFromURL(in.URL)
		}
		key, size, err := s.Storage.Save(io.LimitReader(resp.Body, maxAttachment), name)
		if err != nil {
			return err
		}
		ct := resp.Header.Get("Content-Type")
		if ct == "" {
			ct = guessContentType(name)
		}
		asset, err = s.Store.CreateDocumentAsset(r.Context(), d.ID, u.ID, key, name, ct, size)
		if err != nil {
			return err
		}
	} else {
		raw := in.ContentBase64
		if raw == "" {
			raw = in.Data
		}
		if raw == "" {
			raw = in.Base64
		}
		if raw == "" {
			return badRequest("Provide a URL or base64 data")
		}
		if i := strings.Index(raw, ","); strings.HasPrefix(raw, "data:") && i > 0 {
			raw = raw[i+1:]
		}
		data, err := decodeBase64(raw)
		if err != nil {
			return badRequest("Invalid base64 data")
		}
		name := in.Filename
		if name == "" {
			name = "asset"
		}
		key, size, err := s.Storage.Save(strings.NewReader(string(data)), name)
		if err != nil {
			return err
		}
		asset, err = s.Store.CreateDocumentAsset(r.Context(), d.ID, u.ID, key, name, guessContentType(name), size)
		if err != nil {
			return err
		}
	}
	return s.created(w, asset)
}

func (s *Server) documentAssetFromChatGlobal(w http.ResponseWriter, r *http.Request) error {
	return notFound("Attachment not found")
}

// inlineMediaType reports whether a stored content type may be rendered in the
// browser. HTML, SVG and everything else stay downloads: they can run script on
// this origin.
func inlineMediaType(t string) bool {
	t = strings.ToLower(strings.TrimSpace(strings.Split(t, ";")[0]))
	switch t {
	case "image/png", "image/jpeg", "image/jpg", "image/gif", "image/webp", "image/avif", "image/bmp":
		return true
	}
	return strings.HasPrefix(t, "video/") || strings.HasPrefix(t, "audio/")
}

func (s *Server) serveBlob(w http.ResponseWriter, r *http.Request, key, filename, contentType string, inline bool) error {
	f, ct, err := s.Storage.Open(key)
	if err != nil {
		return notFound("File not found")
	}
	defer f.Close()
	if contentType != "" {
		ct = contentType
	}
	mediaType := strings.TrimSpace(strings.Split(ct, ";")[0])
	if inline && !inlineMediaType(ct) {
		inline = false
	}
	disp := "attachment"
	if inline {
		disp = "inline"
		ct = mediaType
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", disp+"; filename=\""+strings.ReplaceAll(path.Base(filename), "\"", "")+"\"")
	if !inline {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	}
	http.ServeContent(w, r, filename, time.Now(), f)
	return nil
}

func (s *Server) documentAssetGlobal(r *http.Request) (*store.DocumentAsset, string, error) {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return nil, "", err
	}
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return nil, "", err
	}
	asset, key, err := s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil || asset.DocumentID != id {
		return nil, "", notFound("Asset not found")
	}
	return asset, key, nil
}

func (s *Server) viewDocumentAssetGlobal(w http.ResponseWriter, r *http.Request) error {
	asset, key, err := s.documentAssetGlobal(r)
	if err != nil {
		return err
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, true)
}

func (s *Server) rawDocumentAssetGlobal(w http.ResponseWriter, r *http.Request) error {
	asset, key, err := s.documentAssetGlobal(r)
	if err != nil {
		return err
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, true)
}

func (s *Server) deleteDocumentAssetGlobal(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.documentAssetGlobal(r); err != nil {
		return err
	}
	key, err := s.Store.DeleteDocumentAsset(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Asset not found")
	}
	_ = s.Storage.Delete(key)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ---------------- export, revisions, access, misc ----------------

func safeFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "untitled"
	}
	repl := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "\"", "", "\n", " ")
	out := repl.Replace(s)
	if len(out) > 120 {
		out = out[:120]
	}
	return out
}

func (s *Server) exportDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{
		"filename": safeFilename(d.Title) + ".md", "mimeType": "text/markdown",
		"content": d.Content, "version": d.Version, "exportedAt": time.Now().UTC(),
	})
}

func (s *Server) documentRevisionsGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	revs, err := s.Store.DocumentRevisions(r.Context(), d.ID)
	if err != nil {
		return err
	}
	if revs == nil {
		revs = []map[string]any{}
	}
	return s.ok(w, revs)
}

func (s *Server) documentRevisionGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return err
	}
	revID, err := pathInt(r, "revisionId")
	if err != nil {
		return err
	}
	rev, err := s.Store.DocumentRevisionDetail(r.Context(), id, revID)
	if err != nil {
		return notFound("Document revision not found")
	}
	return s.ok(w, rev)
}

func (s *Server) restoreDocumentRevisionGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	revID, err := pathInt(r, "revisionId")
	if err != nil {
		return err
	}
	if err := s.Store.RestoreDocumentRevision(r.Context(), d.ID, revID, u.ID); err != nil {
		return notFound("Document revision not found")
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) setDocumentAccessGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Version   *int      `json:"version"`
		IsPrivate bool      `json:"isPrivate"`
		MemberIDs *[]string `json:"memberIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if !in.IsPrivate && in.MemberIDs != nil {
		return badRequest("Only a private document can be shared with chosen members")
	}
	if d.OwnerUserID != nil && *d.OwnerUserID != u.ID {
		space, _ := s.docSpaceForDoc(r.Context(), d)
		if !s.canManageDocSpace(r, u, space) {
			return forbidden("Only its owner can change document access")
		}
	}
	if err := s.Store.SetDocumentAccess(r.Context(), d.ID, in.IsPrivate, d.OwnerUserID); err != nil {
		return err
	}
	if in.MemberIDs != nil {
		if err := s.Store.SetDocumentMembers(r.Context(), d.ID, *in.MemberIDs); err != nil {
			return err
		}
	} else if !in.IsPrivate {
		_ = s.Store.SetDocumentMembers(r.Context(), d.ID, nil)
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) transferDocumentOwnershipGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Version     *int   `json:"version"`
		OwnerUserID string `json:"ownerUserId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.OwnerUserID) == "" {
		return badRequest("Choose the new owner")
	}
	if d.OwnerUserID != nil && *d.OwnerUserID != u.ID {
		space, _ := s.docSpaceForDoc(r.Context(), d)
		if !s.canManageDocSpace(r, u, space) {
			return forbidden("Only its owner or a Docs admin can transfer ownership")
		}
	}
	if err := s.Store.SetDocumentOwner(r.Context(), d.ID, in.OwnerUserID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) setDocLock(w http.ResponseWriter, r *http.Request, id int, locked bool) error {
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return err
	}
	if err := s.Store.SetDocumentLocked(r.Context(), id, locked); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) lockDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	return s.setDocLock(w, r, id, true)
}

func (s *Server) unlockDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	return s.setDocLock(w, r, id, false)
}

func (s *Server) archiveDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return err
	}
	if err := s.Store.ArchiveDocument(r.Context(), id, true); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) restoreDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return err
	}
	if err := s.Store.ArchiveDocument(r.Context(), id, false); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) duplicateDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Version  *int         `json:"version"`
		Title    *string      `json:"title"`
		ParentID jsonOpt[int] `json:"parentId"`
	}
	_ = decodeJSON(r, &in)
	cp, err := s.Store.DuplicateDocument(r.Context(), d.ID, u.ID)
	if err != nil {
		return err
	}
	cp.Title = d.Title + " (copy)"
	if in.Title != nil && strings.TrimSpace(*in.Title) != "" {
		cp.Title = strings.TrimSpace(*in.Title)
	}
	if in.ParentID.Set {
		cp.ParentID = in.ParentID.Value
	}
	if err := s.Store.UpdateDocument(r.Context(), cp, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), cp.ID)
	if err != nil {
		return err
	}
	return s.created(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) moveDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Version           *int         `json:"version"`
		ProjectID         *int         `json:"projectId"`
		TeamID            *int         `json:"teamId"`
		ParentID          jsonOpt[int] `json:"parentId"`
		Position          *float64     `json:"position"`
		PreviousSiblingID *int         `json:"previousSiblingId"`
		NextSiblingID     *int         `json:"nextSiblingId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	wsID := d.WorkspaceID
	teamID := in.TeamID
	projectID := in.ProjectID
	if projectID != nil && *projectID > 0 {
		p, team, ws, perr := s.projectByID(r, *projectID)
		if perr != nil {
			return notFound("Project not found")
		}
		wsID = ws.ID
		tid := team.ID
		teamID = &tid
		pid := p.ID
		projectID = &pid
	} else if teamID != nil && *teamID > 0 {
		t, _, terr := s.team(r, *teamID)
		if terr != nil {
			return notFound("Team not found")
		}
		wsID = t.WorkspaceID
		tid := t.ID
		teamID = &tid
		projectID = nil
	} else {
		ws, werr := s.Store.WorkspaceByID(r.Context(), wsID)
		if werr != nil || !s.canAccessWorkspace(r, u, ws) {
			return notFound("Workspace not found")
		}
		teamID = nil
		projectID = nil
	}
	var parentID *int
	if in.ParentID.Set {
		parentID = in.ParentID.Value
	}
	if err := s.Store.MoveDocumentToSpace(r.Context(), d.ID, wsID, teamID, projectID, parentID, in.Position); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, s.documentDTO(r.Context(), full, true, u.ID))
}

func (s *Server) documentPreferencesGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		IsFavorite *bool `json:"isFavorite"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.IsFavorite != nil {
		if err := s.Store.SetDocumentFavorite(r.Context(), d.ID, u.ID, *in.IsFavorite); err != nil {
			return err
		}
		return s.ok(w, map[string]any{"isFavorite": *in.IsFavorite})
	}
	return s.ok(w, map[string]any{"isFavorite": s.Store.DocumentIsFavorite(r.Context(), d.ID, u.ID)})
}

func (s *Server) pinDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		IsPinned bool `json:"isPinned"`
		AfterID  *int `json:"afterId"`
		BeforeID *int `json:"beforeId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	var pos *float64
	if in.IsPinned && in.AfterID != nil {
		if other, oerr := s.Store.DocumentByID(r.Context(), *in.AfterID); oerr == nil && other.PinPosition != nil {
			v := *other.PinPosition + 0.5
			pos = &v
		}
	}
	if in.IsPinned && pos == nil && in.BeforeID != nil {
		if other, oerr := s.Store.DocumentByID(r.Context(), *in.BeforeID); oerr == nil && other.PinPosition != nil {
			v := *other.PinPosition - 0.5
			pos = &v
		}
	}
	state, err := s.Store.SetDocumentPin(r.Context(), d.ID, in.IsPinned, pos)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"isPinned": state})
}

func documentEpoch(d *store.Document) string {
	return fmt.Sprintf("00000000-0000-4000-8000-%012d", d.ID)
}

func (s *Server) documentSessionGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	cj := d.ContentJSON
	if cj == nil {
		cj = map[string]any{"type": "doc", "content": []any{}}
	}
	return s.ok(w, map[string]any{
		"documentId": d.ID, "epoch": documentEpoch(d), "version": d.Version, "contentJson": cj,
	})
}

func (s *Server) documentStepsGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	epoch := r.URL.Query().Get("epoch")
	if epoch == "" {
		epoch = documentEpoch(d)
	}
	if epoch != documentEpoch(d) {
		return statusErr(http.StatusConflict, "The document was restored or replaced. Rejoin to continue.")
	}
	version := queryInt(r, "version", 0)
	steps, err := s.Store.DocumentSteps(r.Context(), d.ID, version)
	if err != nil {
		return err
	}
	outSteps := []map[string]any{}
	latest := version
	for _, st := range steps {
		clientID, _ := st["clientId"].(string)
		if v, ok := st["version"].(int); ok {
			latest = v
		}
		outSteps = append(outSteps, map[string]any{"clientId": clientID, "step": st["step"]})
	}
	return s.ok(w, map[string]any{
		"epoch": epoch, "version": latest, "documentVersion": d.Version,
		"hasMore": len(outSteps) >= 1000, "steps": outSteps,
	})
}

func (s *Server) saveDocumentStepsGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.IsLocked || d.ArchivedAt != nil {
		return statusErr(http.StatusConflict, "This document is read-only")
	}
	var in struct {
		Epoch    string `json:"epoch"`
		Version  int    `json:"version"`
		ClientID string `json:"clientId"`
		Steps    []any  `json:"steps"`
		Content  string `json:"content"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Epoch != "" && in.Epoch != documentEpoch(d) {
		return statusErr(http.StatusConflict, "The document was restored or replaced")
	}
	for i, st := range in.Steps {
		if err := s.Store.AppendDocumentStep(r.Context(), d.ID, in.Version+i+1, in.ClientID, st); err != nil {
			return err
		}
	}
	d.Content = in.Content
	// Store the latest content without snapshotting every keystroke.
	if err := s.Store.UpdateDocumentContent(r.Context(), d.ID, in.Content, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	var updatedBy any
	if full.UpdatedByUserID != nil {
		updatedBy = *full.UpdatedByUserID
	}
	return s.ok(w, map[string]any{
		"version": full.Version, "title": full.Title, "updatedAt": full.UpdatedAt, "updatedByUserId": updatedBy,
	})
}

func (s *Server) documentCommentsGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	comments, err := s.Store.DocumentComments(r.Context(), d.ID)
	if err != nil {
		return err
	}
	if comments == nil {
		comments = []store.DocumentComment{}
	}
	return s.ok(w, comments)
}

func (s *Server) addDocumentCommentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, u, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	var in struct {
		Body     string  `json:"body"`
		ParentID *string `json:"parentId"`
		Quote    string  `json:"quote"`
		From     *int    `json:"from"`
		To       *int    `json:"to"`
		Version  int     `json:"version"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Body) == "" {
		return badRequest("Write something first")
	}
	c := &store.DocumentComment{DocumentID: d.ID, ParentID: in.ParentID, Body: in.Body,
		Quote: in.Quote, From: in.From, To: in.To}
	if err := s.Store.AddDocumentComment(r.Context(), c, u.ID); err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": c.ID})
}

func (s *Server) updateDocumentCommentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	if _, _, err := s.loadDocumentForUser(r, id); err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	commentID := r.PathValue("commentId")
	var in struct {
		Body     *string `json:"body"`
		Resolved *bool   `json:"resolved"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Resolved != nil {
		if err := s.Store.ResolveDocumentComment(r.Context(), commentID, *in.Resolved, u.ID); err != nil {
			return err
		}
	}
	if in.Body != nil && strings.TrimSpace(*in.Body) != "" {
		if err := s.Store.UpdateDocumentComment(r.Context(), commentID, *in.Body); err != nil {
			return err
		}
	}
	return s.ok(w, map[string]any{"ok": true})
}

// ---------------- sharing ----------------

var issueKeySeqRe = regexp.MustCompile(`\b([A-Z0-9]+)-([1-9][0-9]{0,8})\b`)

// getDocumentShare reports the current public link of a document without
// changing it.
func (s *Server) getDocumentShare(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.IsPrivate {
		return notFound("Document not found")
	}
	token := ""
	if d.ShareToken != nil && *d.ShareToken != "" && (d.ShareExpiresAt == nil || d.ShareExpiresAt.After(time.Now())) {
		token = *d.ShareToken
	}
	return s.ok(w, map[string]any{
		"token": token, "expiresAt": d.ShareExpiresAt,
		"includeChildren": d.ShareIncludeChildren, "includeIssues": d.ShareIncludeIssues,
	})
}

func (s *Server) shareDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if d.IsPrivate {
		return notFound("Document not found")
	}
	var in struct {
		IncludeChildren *bool           `json:"includeChildren"`
		IncludeIssues   *bool           `json:"includeIssues"`
		ExpiresAt       jsonOpt[string] `json:"expiresAt"`
	}
	_ = decodeJSON(r, &in)
	var token *string
	if d.ShareToken != nil && *d.ShareToken != "" && (d.ShareExpiresAt == nil || d.ShareExpiresAt.After(time.Now())) {
		t := *d.ShareToken
		token = &t
	} else {
		t := randomUUID()
		token = &t
	}
	includeChildren := d.ShareIncludeChildren
	if in.IncludeChildren != nil {
		includeChildren = *in.IncludeChildren
	}
	includeIssues := d.ShareIncludeIssues
	if in.IncludeIssues != nil {
		includeIssues = *in.IncludeIssues
	}
	expires := d.ShareExpiresAt
	if in.ExpiresAt.Set {
		expires = nil
		if in.ExpiresAt.Value != nil && strings.TrimSpace(*in.ExpiresAt.Value) != "" {
			parsed, perr := time.Parse(time.RFC3339, *in.ExpiresAt.Value)
			if perr != nil {
				return badRequest("Invalid expiry time")
			}
			expires = &parsed
		}
	}
	if expires != nil && !expires.After(time.Now()) {
		return badRequest("expiresAt must be in the future")
	}
	if err := s.Store.UpdateDocumentShare(r.Context(), d.ID, token, expires, includeChildren, includeIssues); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": *token, "expiresAt": expires})
}

func (s *Server) unshareDocumentGlobal(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, _, err := s.loadDocumentForUser(r, id)
	if err != nil {
		return err
	}
	if err := s.Store.ShareDocument(r.Context(), d.ID, nil); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) sharedDocumentBundle(r *http.Request, token string, pageID int) (map[string]any, error) {
	d, err := s.Store.DocumentByShareToken(r.Context(), token)
	if err != nil {
		return nil, notFound("Not found")
	}
	if d.IsPrivate || d.ArchivedAt != nil {
		return nil, notFound("Not found")
	}
	space, _ := s.docSpaceForDoc(r.Context(), d)
	// Collect the shared pages.
	pages := []map[string]any{{"id": d.ID, "parentId": nil, "title": d.Title, "icon": d.Icon}}
	pageDocs := map[int]store.Document{d.ID: *d}
	if d.ShareIncludeChildren {
		all, _ := s.Store.DocumentsInSpace(r.Context(), space, "", false, "")
		children := map[int][]store.Document{}
		for _, doc := range all {
			if doc.ParentID != nil && !doc.IsPrivate && doc.ArchivedAt == nil {
				children[*doc.ParentID] = append(children[*doc.ParentID], doc)
			}
		}
		queue := []int{d.ID}
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, ch := range children[cur] {
				if _, seen := pageDocs[ch.ID]; seen {
					continue
				}
				pageDocs[ch.ID] = ch
				var pid any
				if ch.ParentID != nil {
					pid = *ch.ParentID
				}
				pages = append(pages, map[string]any{"id": ch.ID, "parentId": pid, "title": ch.Title, "icon": ch.Icon})
				queue = append(queue, ch.ID)
			}
		}
	}
	targetID := d.ID
	if pageID > 0 {
		if _, ok := pageDocs[pageID]; !ok {
			return nil, notFound("Not found")
		}
		targetID = pageID
	}
	doc := pageDocs[targetID]
	spaceName := ""
	var spaceKey any
	var project *store.Project
	if d.ProjectID > 0 {
		if p, err := s.Store.ProjectByID(r.Context(), d.ProjectID); err == nil {
			project = p
			spaceName = p.Name
			spaceKey = p.Key
		}
	} else if d.TeamID != nil {
		if t, err := s.Store.TeamByID(r.Context(), *d.TeamID); err == nil {
			spaceName = t.Name
		}
	} else if ws, err := s.Store.WorkspaceByID(r.Context(), d.WorkspaceID); err == nil {
		spaceName = ws.Name
	}
	issues := []map[string]any{}
	if d.ShareIncludeIssues && project != nil {
		seqs := map[int]bool{}
		for _, page := range pageDocs {
			text := page.Content + " " + fmt.Sprint(page.ContentJSON)
			for _, m := range issueKeySeqRe.FindAllStringSubmatch(text, -1) {
				if m[1] == project.Key {
					if n, err := strconv.Atoi(m[2]); err == nil {
						seqs[n] = true
					}
				}
			}
		}
		if len(seqs) > 0 {
			list, _ := s.Store.ListIssues(r.Context(), store.IssueFilter{ProjectID: project.ID, Limit: 500})
			for i := range list {
				if !seqs[list[i].SequenceNumber] {
					continue
				}
				colName := list[i].ColumnName
				colColor := "#888888"
				if c, cerr := s.Store.ColumnByID(r.Context(), list[i].ColumnID); cerr == nil {
					colColor = c.Color
				}
				issues = append(issues, map[string]any{
					"id": list[i].ID, "sequence": list[i].SequenceNumber, "title": list[i].Title,
					"state": map[string]any{"name": colName, "color": colColor},
				})
			}
		}
	}
	return map[string]any{
		"space": map[string]any{"name": spaceName, "key": spaceKey},
		"document": map[string]any{
			"id": doc.ID, "title": doc.Title, "icon": doc.Icon, "cover": doc.Cover,
			"coverPosition": doc.CoverPosition, "content": doc.Content,
			"contentJson": doc.ContentJSON, "fullWidth": doc.FullWidth, "updatedAt": doc.UpdatedAt,
		},
		"pages": pages, "issues": issues,
	}, nil
}

func (s *Server) publicDocument(w http.ResponseWriter, r *http.Request) error {
	bundle, err := s.sharedDocumentBundle(r, r.PathValue("token"), 0)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
}

func (s *Server) publicSubdocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	bundle, err := s.sharedDocumentBundle(r, r.PathValue("token"), id)
	if err != nil {
		return err
	}
	return s.ok(w, bundle)
}

func (s *Server) publicDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	d, err := s.Store.DocumentByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Document not found")
	}
	asset, key, err := s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Asset not found")
	}
	if asset.DocumentID != d.ID {
		// Allow assets of subpages opened by the same link.
		if d.ShareIncludeChildren {
			pages, _ := s.Store.DocumentsInSpace(r.Context(), store.DocumentSpace{WorkspaceID: d.WorkspaceID, TeamID: d.TeamID, ProjectID: func() *int {
				if d.ProjectID > 0 {
					v := d.ProjectID
					return &v
				}
				return nil
			}()}, "", false, "")
			allowed := false
			for _, p := range pages {
				if p.ID == asset.DocumentID {
					allowed = true
					break
				}
			}
			if !allowed {
				return notFound("Asset not found")
			}
		} else {
			return notFound("Asset not found")
		}
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, true)
}

// ---------------- note boards ----------------

func noteBoardDTO(n *store.NoteBoard, withCanvas bool) map[string]any {
	var canvas any = map[string]any{"nodes": []any{}, "edges": []any{}}
	if n.Canvas != nil {
		canvas = n.Canvas
	}
	members := n.MemberIDs
	if members == nil {
		members = []string{}
	}
	vis := n.Visibility
	if vis == "" {
		if n.OwnerUserID == nil || *n.OwnerUserID == "" {
			vis = "public"
		} else if len(members) > 0 {
			vis = "restricted"
		} else {
			vis = "private"
		}
	}
	m := map[string]any{
		"id": n.ID, "projectId": n.ProjectID, "ownerUserId": n.OwnerUserID,
		"createdByUserId": n.CreatedByUserID, "visibility": vis, "memberIds": members,
		"name": n.Name, "createdAt": n.CreatedAt, "updatedAt": n.UpdatedAt,
	}
	if withCanvas {
		m["canvas"] = canvas
	}
	return m
}

func (s *Server) listProjectNoteBoards(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	boards, err := s.Store.NoteBoardsForUser(r.Context(), p.ID, u.ID, strings.TrimSpace(r.URL.Query().Get("q")))
	if err != nil {
		return err
	}
	out := []map[string]any{}
	for i := range boards {
		out = append(out, noteBoardDTO(&boards[i], false))
	}
	return s.ok(w, out)
}

func (s *Server) noteBoardAccessCandidates(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	users, _ := s.Store.DocumentAccessCandidates(r.Context(), p.ID)
	out := []map[string]any{}
	for _, m := range users {
		kind := "member"
		if m.IsAgent {
			kind = "agent"
		}
		out = append(out, map[string]any{"userId": m.ID, "name": m.Name, "image": m.Image,
			"kind": kind, "canAccess": true})
	}
	return s.ok(w, out)
}

func (s *Server) listNoteBoardsAcross(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	allowed := map[int]bool{}
	for _, p := range projects {
		allowed[p.ID] = true
	}
	ids := parseIDList(r.URL.Query().Get("ids"))
	if len(ids) == 0 {
		ids = make([]int, 0, len(projects))
		for _, p := range projects {
			ids = append(ids, p.ID)
		}
	} else {
		filtered := []int{}
		for _, id := range ids {
			if allowed[id] {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	visibilities := []string{}
	if v := strings.TrimSpace(r.URL.Query().Get("visibility")); v != "" {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				visibilities = append(visibilities, part)
			}
		}
	}
	createdBy := []string{}
	if v := strings.TrimSpace(r.URL.Query().Get("createdBy")); v != "" {
		for _, part := range strings.Split(v, ",") {
			part = strings.TrimSpace(part)
			if part != "" {
				createdBy = append(createdBy, part)
			}
		}
	}
	sortKey := r.URL.Query().Get("sort")
	if sortKey == "" {
		sortKey = "updated"
	}
	dir := r.URL.Query().Get("dir")
	if dir == "" {
		if sortKey == "updated" {
			dir = "desc"
		} else {
			dir = "asc"
		}
	}
	page := queryInt(r, "page", 1)
	if page < 1 {
		page = 1
	}
	pageSize := queryInt(r, "pageSize", 20)
	if pageSize <= 0 {
		pageSize = 20
	}
	items, total, err := s.Store.NoteBoardsAcrossPage(r.Context(), u.ID, ids, search, visibilities, createdBy, sortKey, dir, pageSize, (page-1)*pageSize)
	if err != nil {
		return err
	}
	if items == nil {
		items = []map[string]any{}
	}
	return s.ok(w, webPage(items, total, page, pageSize))
}

func (s *Server) noteBoardCreators(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	allowed := map[int]bool{}
	for _, p := range projects {
		allowed[p.ID] = true
	}
	ids := parseIDList(r.URL.Query().Get("ids"))
	if len(ids) == 0 {
		for _, p := range projects {
			ids = append(ids, p.ID)
		}
	} else {
		filtered := []int{}
		for _, id := range ids {
			if allowed[id] {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	out, err := s.Store.NoteBoardCreatorOptions(r.Context(), u.ID, ids)
	if err != nil {
		return err
	}
	return s.ok(w, out)
}

func (s *Server) noteBoardProjects(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return err
	}
	projects, _ := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	allowed := map[int]bool{}
	for _, p := range projects {
		if p.ArchivedAt == nil {
			allowed[p.ID] = true
		}
	}
	ids := parseIDList(r.URL.Query().Get("ids"))
	if len(ids) == 0 {
		ids = make([]int, 0, len(projects))
		for _, p := range projects {
			if p.ArchivedAt == nil {
				ids = append(ids, p.ID)
			}
		}
	} else {
		filtered := []int{}
		for _, id := range ids {
			if allowed[id] {
				filtered = append(filtered, id)
			}
		}
		ids = filtered
	}
	return s.ok(w, ids)
}

func (s *Server) createNoteBoard(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Name       string         `json:"name"`
		Visibility string         `json:"visibility"`
		Canvas     map[string]any `json:"canvas"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("A board needs a name")
	}
	if in.Visibility == "" {
		in.Visibility = "public"
	}
	if in.Visibility != "public" && in.Visibility != "private" {
		return badRequest("visibility must be public or private")
	}
	n := store.NoteBoard{ProjectID: p.ID, Name: strings.TrimSpace(in.Name), Visibility: in.Visibility, Canvas: in.Canvas}
	if err := s.Store.CreateNoteBoard(r.Context(), &n, u.ID); err != nil {
		return err
	}
	full, _ := s.Store.NoteBoardByID(r.Context(), n.ID)
	return s.created(w, noteBoardDTO(full, true))
}

func (s *Server) resolveNoteBoard(r *http.Request) (*store.NoteBoard, *store.User, error) {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return nil, nil, err
	}
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "boardId")
	if err != nil {
		return nil, nil, err
	}
	n, err := s.Store.NoteBoardByID(r.Context(), id)
	if err != nil || n.ProjectID != p.ID {
		return nil, nil, notFound("Board not found")
	}
	if n.OwnerUserID != nil && *n.OwnerUserID != u.ID && !containsString(n.MemberIDs, u.ID) {
		return nil, nil, notFound("Board not found")
	}
	return n, u, nil
}

func (s *Server) getNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, _, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	return s.ok(w, noteBoardDTO(n, true))
}

func (s *Server) updateNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, u, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	var in struct {
		Name       *string        `json:"name"`
		Canvas     map[string]any `json:"canvas"`
		Visibility *string        `json:"visibility"`
		MemberIDs  *[]string      `json:"memberIds"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil {
		if strings.TrimSpace(*in.Name) == "" {
			return badRequest("A board needs a name")
		}
		n.Name = strings.TrimSpace(*in.Name)
	}
	if in.Canvas != nil {
		n.Canvas = in.Canvas
	}
	if in.Visibility != nil || in.MemberIDs != nil {
		if n.CreatedByUserID == nil || *n.CreatedByUserID != u.ID {
			return forbidden("Only the board creator can change who sees the board")
		}
		vis := n.Visibility
		if in.Visibility != nil {
			vis = *in.Visibility
		}
		if vis != "public" && vis != "private" && vis != "restricted" {
			return badRequest("Invalid visibility")
		}
		if in.MemberIDs != nil && vis != "restricted" {
			return badRequest("Members can only be granted access to a restricted board")
		}
		if vis == "public" {
			n.OwnerUserID = nil
			n.MemberIDs = []string{}
		} else {
			owner := u.ID
			n.OwnerUserID = &owner
			if vis != "restricted" {
				n.MemberIDs = []string{}
			} else if in.MemberIDs != nil {
				clean := []string{}
				for _, id := range *in.MemberIDs {
					if id != u.ID && id != "" && !containsString(clean, id) {
						clean = append(clean, id)
					}
				}
				n.MemberIDs = clean
			}
		}
		n.Visibility = vis
	}
	if err := s.Store.UpdateNoteBoard(r.Context(), n); err != nil {
		return err
	}
	full, _ := s.Store.NoteBoardByID(r.Context(), n.ID)
	return s.ok(w, noteBoardDTO(full, true))
}

func (s *Server) deleteNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, u, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	// A private/restricted board is deleted only by its creator; a project owner can delete any.
	if n.OwnerUserID != nil && *n.OwnerUserID != u.ID {
		if _, _, _, perr := s.project(r, r.PathValue("projectRef")); perr != nil {
			return perr
		}
		role := s.Store.ProjectRole(r.Context(), n.ProjectID, u.ID)
		if role != "admin" && role != "owner" {
			return forbidden("Only the board creator or a project owner can delete the board")
		}
	}
	if err := s.Store.DeleteNoteBoard(r.Context(), n.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
