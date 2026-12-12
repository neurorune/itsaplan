package api

import (
	"io"
	"net/http"
	"path"
	"strconv"
	"strings"
	"time"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerDocuments(mux *http.ServeMux) {
	mux.HandleFunc("GET /projects/documents", s.h(s.listDocsAcrossProjects))
	mux.HandleFunc("GET /projects/documents/search", s.h(s.searchDocsAcrossProjects))

	mux.HandleFunc("GET /projects/{projectRef}/documents", s.h(s.listDocuments))
	mux.HandleFunc("GET /projects/{projectRef}/documents/access-candidates", s.h(s.documentAccessCandidates))
	mux.HandleFunc("GET /projects/{projectRef}/documents/for-you", s.h(s.documentsForYou))
	// Registered under a private prefix to avoid a ServeMux ambiguity with
	// documents/{documentId}/issues; middleware rewrites the public paths.
	mux.HandleFunc("GET /projects/{projectRef}/document-links/issue/{issueId}", s.h(s.documentsForIssue))
	mux.HandleFunc("GET /projects/{projectRef}/document-links/initiative/{initiativeId}", s.h(s.documentsForInitiative))
	mux.HandleFunc("POST /projects/{projectRef}/documents", s.h(s.createDocument))

	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}", s.h(s.getDocument))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}", s.h(s.updateDocument))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}", s.h(s.deleteDocument))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/issues", s.h(s.documentIssues))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/issues", s.h(s.linkDocumentIssue))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/issues/{issueId}", s.h(s.unlinkDocumentIssue))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/initiatives", s.h(s.documentInitiatives))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/initiatives", s.h(s.linkDocumentInitiative))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/initiatives/{initiativeId}", s.h(s.unlinkDocumentInitiative))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets", s.h(s.listDocumentAssets))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/assets", s.h(s.uploadDocumentAsset))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/assets/import", s.h(s.importDocumentAsset))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets/{publicId}/view", s.h(s.viewDocumentAsset))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/assets/{publicId}/raw", s.h(s.rawDocumentAsset))
	mux.HandleFunc("DELETE /projects/{projectRef}/documents/{documentId}/assets/{publicId}", s.h(s.deleteDocumentAsset))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/export", s.h(s.exportDocument))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/revisions", s.h(s.documentRevisions))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/revisions/{revisionId}", s.h(s.documentRevision))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/revisions/{revisionId}/restore", s.h(s.restoreDocumentRevision))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/access", s.h(s.setDocumentAccess))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/ownership", s.h(s.transferDocumentOwnership))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/lock", s.h(s.lockDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/unlock", s.h(s.unlockDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/archive", s.h(s.archiveDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/restore", s.h(s.restoreDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/duplicate", s.h(s.duplicateDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/move", s.h(s.moveDocument))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/preferences", s.h(s.documentPreferences))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/pin", s.h(s.pinDocument))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/session", s.h(s.documentSession))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/steps", s.h(s.documentSteps))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/steps", s.h(s.saveDocumentSteps))
	mux.HandleFunc("GET /projects/{projectRef}/documents/{documentId}/comments", s.h(s.documentComments))
	mux.HandleFunc("POST /projects/{projectRef}/documents/{documentId}/comments", s.h(s.addDocumentComment))
	mux.HandleFunc("PATCH /projects/{projectRef}/documents/{documentId}/comments/{commentId}", s.h(s.updateDocumentComment))

	mux.HandleFunc("GET /documents/{documentId}/location", s.h(s.documentLocation))
	mux.HandleFunc("POST /documents/{documentId}/share", s.h(s.shareDocument))
	mux.HandleFunc("DELETE /documents/{documentId}/share", s.h(s.unshareDocument))
	mux.HandleFunc("GET /share/document/{token}", s.h(s.publicDocument))
	mux.HandleFunc("GET /share/document/{token}/documents/{documentId}", s.h(s.publicSubdocument))
	mux.HandleFunc("GET /share/document/{token}/assets/{publicId}/raw", s.h(s.publicDocumentAsset))

	mux.HandleFunc("GET /projects/note-boards", s.h(s.listNoteBoardsAcross))
	mux.HandleFunc("GET /projects/note-boards/creators/options", s.h(s.noteBoardCreators))
	mux.HandleFunc("GET /projects/note-boards/projects/options", s.h(s.noteBoardProjects))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards", s.h(s.listNoteBoards))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards/access-candidates", s.h(s.documentAccessCandidates))
	mux.HandleFunc("POST /projects/{projectRef}/note-boards", s.h(s.createNoteBoard))
	mux.HandleFunc("GET /projects/{projectRef}/note-boards/{boardId}", s.h(s.getNoteBoard))
	mux.HandleFunc("PATCH /projects/{projectRef}/note-boards/{boardId}", s.h(s.updateNoteBoard))
	mux.HandleFunc("DELETE /projects/{projectRef}/note-boards/{boardId}", s.h(s.deleteNoteBoard))
}

// ---------------- documents ----------------

func (s *Server) documentProjectIDs(r *http.Request) ([]int, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, err
	}
	ws, err := s.workspace(r)
	if err != nil {
		return nil, err
	}
	projects, err := s.Store.ProjectsForUser(r.Context(), ws.ID, u.ID, s.Store.IsWorkspaceManager(r.Context(), ws.ID, u.ID))
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(projects))
	for _, p := range projects {
		ids = append(ids, p.ID)
	}
	return ids, nil
}

func (s *Server) listDocsAcrossProjects(w http.ResponseWriter, r *http.Request) error {
	ids, err := s.documentProjectIDs(r)
	if err != nil {
		return err
	}
	docs, err := s.Store.DocumentsForProjects(r.Context(), ids, queryInt(r, "limit", 100))
	if err != nil {
		return err
	}
	return s.ok(w, docs)
}

func (s *Server) searchDocsAcrossProjects(w http.ResponseWriter, r *http.Request) error {
	ids, err := s.documentProjectIDs(r)
	if err != nil {
		return err
	}
	docs, err := s.Store.SearchDocuments(r.Context(), ids, r.URL.Query().Get("q"), queryInt(r, "limit", 20))
	if err != nil {
		return err
	}
	return s.ok(w, docs)
}

func (s *Server) listDocuments(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	docs, err := s.Store.Documents(r.Context(), p.ID, queryBool(r, "archived"))
	if err != nil {
		return err
	}
	return s.ok(w, docs)
}

func (s *Server) documentAccessCandidates(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	users, err := s.Store.DocumentAccessCandidates(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, users)
}

func (s *Server) documentsForYou(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	items, err := s.Store.DocumentInbox(r.Context(), p.ID, u.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) documentsForIssue(w http.ResponseWriter, r *http.Request) error {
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
	return s.ok(w, docs)
}

func (s *Server) documentsForInitiative(w http.ResponseWriter, r *http.Request) error {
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
	return s.ok(w, docs)
}

func (s *Server) createDocument(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in store.Document
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Title) == "" {
		in.Title = "Untitled"
	}
	in.ProjectID = p.ID
	if err := s.Store.CreateDocument(r.Context(), &in, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), in.ID)
	if err != nil {
		return err
	}
	return s.created(w, full)
}

// resolveDocument loads a document and checks it belongs to the project in the path.
func (s *Server) resolveDocument(r *http.Request) (*store.Document, *store.Project, error) {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return nil, nil, err
	}
	id, err := pathInt(r, "documentId")
	if err != nil {
		return nil, nil, err
	}
	d, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil || d.ProjectID != p.ID {
		return nil, nil, notFound("Document not found")
	}
	return d, p, nil
}

func (s *Server) getDocument(w http.ResponseWriter, r *http.Request) error {
	d, p, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	issues, _ := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	initiatives, _ := s.Store.LinkedDocumentInitiatives(r.Context(), d.ID)
	comments, _ := s.Store.DocumentComments(r.Context(), d.ID)
	assets, _ := s.Store.DocumentAssets(r.Context(), d.ID)
	children := []store.Document{}
	all, _ := s.Store.Documents(r.Context(), p.ID, false)
	for _, x := range all {
		if x.ParentID != nil && *x.ParentID == d.ID {
			children = append(children, x)
		}
	}
	return s.ok(w, map[string]any{"document": d, "issues": issues, "initiatives": initiatives,
		"comments": comments, "assets": assets, "children": children})
}

func (s *Server) updateDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		Title     *string        `json:"title"`
		Content   *string        `json:"content"`
		Icon      *string        `json:"icon"`
		Metadata  map[string]any `json:"metadata"`
		FullWidth *bool          `json:"fullWidth"`
		IsPrivate *bool          `json:"isPrivate"`
		ParentID  *int           `json:"parentId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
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
	if in.Icon != nil {
		d.Icon = in.Icon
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
	if in.ParentID != nil {
		if *in.ParentID == d.ID {
			return badRequest("A page cannot be its own parent")
		}
		d.ParentID = in.ParentID
	}
	if err := s.Store.UpdateDocument(r.Context(), d, u.ID); err != nil {
		return err
	}
	full, err := s.Store.DocumentByID(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, full)
}

func (s *Server) deleteDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteDocument(r.Context(), d.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) documentIssues(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	issues, err := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, issues)
}

func (s *Server) linkDocumentIssue(w http.ResponseWriter, r *http.Request) error {
	d, p, err := s.resolveDocument(r)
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
	if err != nil || x.ProjectID != p.ID {
		return notFound("Issue not found")
	}
	if err := s.Store.LinkDocumentIssue(r.Context(), d.ID, x.ID); err != nil {
		return err
	}
	issues, _ := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	return s.ok(w, issues)
}

func (s *Server) unlinkDocumentIssue(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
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
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) documentInitiatives(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	items, err := s.Store.LinkedDocumentInitiatives(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, items)
}

func (s *Server) linkDocumentInitiative(w http.ResponseWriter, r *http.Request) error {
	d, p, err := s.resolveDocument(r)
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
	if err != nil || x.ProjectID != p.ID {
		return notFound("Initiative not found")
	}
	if err := s.Store.LinkDocumentInitiative(r.Context(), d.ID, x.ID); err != nil {
		return err
	}
	items, _ := s.Store.LinkedDocumentInitiatives(r.Context(), d.ID)
	return s.ok(w, items)
}

func (s *Server) unlinkDocumentInitiative(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "initiativeId")
	if err != nil {
		return err
	}
	if err := s.Store.UnlinkDocumentInitiative(r.Context(), d.ID, id); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) listDocumentAssets(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	assets, err := s.Store.DocumentAssets(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, assets)
}

func (s *Server) uploadDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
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
	asset, err := s.Store.CreateDocumentAsset(r.Context(), d.ID, key, header.Filename, ct, size)
	if err != nil {
		return err
	}
	return s.created(w, asset)
}

func (s *Server) importDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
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
	var asset *store.Attachment
	if in.URL != "" {
		client := &http.Client{Timeout: 30 * time.Second}
		resp, err := client.Get(in.URL)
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
		asset, err = s.Store.CreateDocumentAsset(r.Context(), d.ID, key, name, ct, size)
		if err != nil {
			return err
		}
	} else {
		raw := in.Data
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
		asset, err = s.Store.CreateDocumentAsset(r.Context(), d.ID, key, name, guessContentType(name), size)
		if err != nil {
			return err
		}
	}
	return s.created(w, asset)
}

// serveBlob streams a stored file with a download or inline disposition.
func (s *Server) serveBlob(w http.ResponseWriter, r *http.Request, key, filename, contentType string, inline bool) error {
	f, ct, err := s.Storage.Open(key)
	if err != nil {
		return notFound("File not found")
	}
	defer f.Close()
	if contentType != "" {
		ct = contentType
	}
	disp := "attachment"
	if inline {
		disp = "inline"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("Content-Disposition", disp+"; filename=\""+strings.ReplaceAll(path.Base(filename), "\"", "")+"\"")
	http.ServeContent(w, r, filename, time.Now(), f)
	return nil
}

func (s *Server) documentAsset(r *http.Request) (*store.Attachment, string, error) {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return nil, "", err
	}
	asset, key, err := s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil || asset.IssueID != d.ID {
		return nil, "", notFound("Asset not found")
	}
	return asset, key, nil
}

func (s *Server) viewDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	asset, key, err := s.documentAsset(r)
	if err != nil {
		return err
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, true)
}

func (s *Server) rawDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	asset, key, err := s.documentAsset(r)
	if err != nil {
		return err
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, false)
}

func (s *Server) deleteDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	if _, _, err := s.resolveDocument(r); err != nil {
		return err
	}
	key, err := s.Store.DeleteDocumentAsset(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Asset not found")
	}
	_ = s.Storage.Delete(key)
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) exportDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	format := r.URL.Query().Get("format")
	if format == "" || format == "md" {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", "attachment; filename=\""+safeFilename(d.Title)+".md\"")
		_, _ = io.WriteString(w, "# "+d.Title+"\n\n"+d.Content)
		return nil
	}
	return s.ok(w, d)
}

func safeFilename(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "document"
	}
	repl := strings.NewReplacer("/", "-", "\\", "-", ":", "-", "\"", "", "\n", " ")
	return repl.Replace(s)
}

func (s *Server) documentRevisions(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	revs, err := s.Store.DocumentRevisions(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, revs)
}

func (s *Server) documentRevision(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	version, err := pathInt(r, "revisionId")
	if err != nil {
		return err
	}
	rev, err := s.Store.DocumentRevision(r.Context(), d.ID, version)
	if err != nil {
		return notFound("Revision not found")
	}
	return s.ok(w, rev)
}

func (s *Server) restoreDocumentRevision(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	version, err := pathInt(r, "revisionId")
	if err != nil {
		return err
	}
	if err := s.Store.RestoreDocumentRevision(r.Context(), d.ID, version, u.ID); err != nil {
		return notFound("Revision not found")
	}
	full, _ := s.Store.DocumentByID(r.Context(), d.ID)
	return s.ok(w, full)
}

func (s *Server) setDocumentAccess(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	var in struct {
		IsPrivate bool    `json:"isPrivate"`
		OwnerID   *string `json:"ownerUserId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if err := s.Store.SetDocumentAccess(r.Context(), d.ID, in.IsPrivate, in.OwnerID); err != nil {
		return err
	}
	full, _ := s.Store.DocumentByID(r.Context(), d.ID)
	return s.ok(w, full)
}

func (s *Server) transferDocumentOwnership(w http.ResponseWriter, r *http.Request) error {
	return s.setDocumentAccess(w, r)
}

func (s *Server) lockDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if err := s.Store.SetDocumentLocked(r.Context(), d.ID, true); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "locked": true})
}

func (s *Server) unlockDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if err := s.Store.SetDocumentLocked(r.Context(), d.ID, false); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true, "locked": false})
}

func (s *Server) archiveDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if err := s.Store.ArchiveDocument(r.Context(), d.ID, true); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) restoreDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if err := s.Store.ArchiveDocument(r.Context(), d.ID, false); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) duplicateDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	copyDoc, err := s.Store.DuplicateDocument(r.Context(), d.ID, u.ID)
	if err != nil {
		return err
	}
	return s.created(w, copyDoc)
}

func (s *Server) moveDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	var in struct {
		ProjectID int    `json:"projectId"`
		Project   string `json:"project"`
		ParentID  *int   `json:"parentId"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	target := d.ProjectID
	if in.Project != "" {
		p, _, _, err := s.project(r, in.Project)
		if err != nil {
			return notFound("Target project not found")
		}
		target = p.ID
	} else if in.ProjectID > 0 {
		p, _, _, err := s.projectByID(r, in.ProjectID)
		if err != nil {
			return notFound("Target project not found")
		}
		target = p.ID
	}
	if err := s.Store.MoveDocument(r.Context(), d.ID, target, in.ParentID); err != nil {
		return err
	}
	full, _ := s.Store.DocumentByID(r.Context(), d.ID)
	return s.ok(w, full)
}

func (s *Server) documentPreferences(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in struct {
		FullWidth *bool          `json:"fullWidth"`
		Metadata  map[string]any `json:"metadata"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.FullWidth != nil {
		d.FullWidth = *in.FullWidth
	}
	if in.Metadata != nil {
		d.Metadata = in.Metadata
	}
	if err := s.Store.UpdateDocument(r.Context(), d, u.ID); err != nil {
		return err
	}
	full, _ := s.Store.DocumentByID(r.Context(), d.ID)
	return s.ok(w, full)
}

func (s *Server) pinDocument(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	pinned := true
	if v := r.URL.Query().Get("pinned"); v == "0" || v == "false" {
		pinned = false
	}
	var in struct {
		Pinned *bool `json:"pinned"`
	}
	_ = decodeJSON(r, &in)
	if in.Pinned != nil {
		pinned = *in.Pinned
	}
	state, err := s.Store.PinDocument(r.Context(), d.ID, pinned)
	if err != nil {
		return err
	}
	return s.ok(w, map[string]any{"pinned": state})
}

func (s *Server) documentSession(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	return s.ok(w, map[string]any{"documentId": d.ID, "version": d.Version, "userId": u.ID, "name": u.Name})
}

func (s *Server) documentSteps(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	if _, _, _, err := s.projectByID(r, d.ProjectID); err != nil {
		return err
	}
	steps, err := s.Store.DocumentSteps(r.Context(), d.ID, queryInt(r, "version", 0))
	if err != nil {
		return err
	}
	return s.ok(w, steps)
}

func (s *Server) saveDocumentSteps(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	var in struct {
		Version  int    `json:"version"`
		ClientID string `json:"clientId"`
		Steps    []any  `json:"steps"`
		Step     any    `json:"step"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	steps := in.Steps
	if in.Step != nil {
		steps = append(steps, in.Step)
	}
	for i, st := range steps {
		if err := s.Store.AppendDocumentStep(r.Context(), d.ID, in.Version+i, in.ClientID, st); err != nil {
			return err
		}
	}
	full, _ := s.Store.DocumentByID(r.Context(), d.ID)
	return s.ok(w, map[string]any{"version": full.Version, "saved": len(steps)})
}

func (s *Server) documentComments(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	comments, err := s.Store.DocumentComments(r.Context(), d.ID)
	if err != nil {
		return err
	}
	return s.ok(w, comments)
}

func (s *Server) addDocumentComment(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in store.DocumentComment
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Body) == "" {
		return badRequest("Write something first")
	}
	in.DocumentID = d.ID
	if err := s.Store.AddDocumentComment(r.Context(), &in, u.ID); err != nil {
		return err
	}
	return s.created(w, in)
}

func (s *Server) updateDocumentComment(w http.ResponseWriter, r *http.Request) error {
	d, _, err := s.resolveDocument(r)
	if err != nil {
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
	if in.Body != nil && *in.Body != "" {
		if err := s.Store.UpdateDocumentComment(r.Context(), commentID, *in.Body); err != nil {
			return err
		}
	}
	comments, _ := s.Store.DocumentComments(r.Context(), d.ID)
	return s.ok(w, comments)
}

func (s *Server) documentLocation(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return notFound("Document not found")
	}
	p, err := s.Store.ProjectByID(r.Context(), d.ProjectID)
	if err != nil {
		return notFound("Document not found")
	}
	return s.ok(w, map[string]any{"projectId": p.ID, "projectKey": p.Key, "projectName": p.Name})
}

func (s *Server) shareDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return notFound("Document not found")
	}
	if _, _, _, err := s.projectByID(r, d.ProjectID); err != nil {
		return notFound("Document not found")
	}
	token := randomToken(24)
	if err := s.Store.ShareDocument(r.Context(), d.ID, &token); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"token": token, "url": "/share/document/" + token})
}

func (s *Server) unshareDocument(w http.ResponseWriter, r *http.Request) error {
	id, err := pathInt(r, "documentId")
	if err != nil {
		return err
	}
	d, err := s.Store.DocumentByID(r.Context(), id)
	if err != nil {
		return notFound("Document not found")
	}
	if _, _, _, err := s.projectByID(r, d.ProjectID); err != nil {
		return notFound("Document not found")
	}
	if err := s.Store.ShareDocument(r.Context(), d.ID, nil); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}

func (s *Server) publicDocument(w http.ResponseWriter, r *http.Request) error {
	d, err := s.Store.DocumentByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Document not found")
	}
	issues, _ := s.Store.LinkedDocumentIssues(r.Context(), d.ID)
	return s.ok(w, map[string]any{"document": d, "issues": issues})
}

func mustInt(s string) int {
	n, _ := strconv.Atoi(s)
	return n
}

func (s *Server) publicSubdocument(w http.ResponseWriter, r *http.Request) error {
	d, err := s.Store.DocumentByShareToken(r.Context(), r.PathValue("token"))
	if err != nil {
		return notFound("Document not found")
	}
	sub, err := s.Store.DocumentByID(r.Context(), mustInt(r.PathValue("documentId")))
	if err != nil || sub.ProjectID != d.ProjectID {
		return notFound("Document not found")
	}
	return s.ok(w, sub)
}

func (s *Server) publicDocumentAsset(w http.ResponseWriter, r *http.Request) error {
	if _, err := s.Store.DocumentByShareToken(r.Context(), r.PathValue("token")); err != nil {
		return notFound("Document not found")
	}
	asset, key, err := s.Store.DocumentAssetByPublicID(r.Context(), r.PathValue("publicId"))
	if err != nil {
		return notFound("Asset not found")
	}
	return s.serveBlob(w, r, key, asset.Filename, asset.ContentType, true)
}

// ---------------- note boards ----------------

func (s *Server) listNoteBoardsAcross(w http.ResponseWriter, r *http.Request) error {
	ids, err := s.documentProjectIDs(r)
	if err != nil {
		return err
	}
	out := []store.NoteBoard{}
	for _, id := range ids {
		boards, _ := s.Store.NoteBoards(r.Context(), id)
		out = append(out, boards...)
	}
	return s.ok(w, out)
}

func (s *Server) noteBoardCreators(w http.ResponseWriter, r *http.Request) error {
	return s.ok(w, []any{})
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
	type option struct {
		ID   int    `json:"id"`
		Key  string `json:"key"`
		Name string `json:"name"`
	}
	out := []option{}
	for _, p := range projects {
		out = append(out, option{p.ID, p.Key, p.Name})
	}
	return s.ok(w, out)
}

func (s *Server) listNoteBoards(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	boards, err := s.Store.NoteBoards(r.Context(), p.ID)
	if err != nil {
		return err
	}
	return s.ok(w, boards)
}

func (s *Server) createNoteBoard(w http.ResponseWriter, r *http.Request) error {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return err
	}
	u, _ := s.requireUser(r)
	var in store.NoteBoard
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		in.Name = "Notes"
	}
	in.ProjectID = p.ID
	if err := s.Store.CreateNoteBoard(r.Context(), &in, u.ID); err != nil {
		return err
	}
	full, _ := s.Store.NoteBoardByID(r.Context(), in.ID)
	return s.created(w, full)
}

func (s *Server) resolveNoteBoard(r *http.Request) (*store.NoteBoard, error) {
	p, _, _, err := s.project(r, r.PathValue("projectRef"))
	if err != nil {
		return nil, err
	}
	id, err := pathInt(r, "boardId")
	if err != nil {
		return nil, err
	}
	n, err := s.Store.NoteBoardByID(r.Context(), id)
	if err != nil || n.ProjectID != p.ID {
		return nil, notFound("Note board not found")
	}
	return n, nil
}

func (s *Server) getNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	return s.ok(w, n)
}

func (s *Server) updateNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	var in struct {
		Name   *string        `json:"name"`
		Canvas map[string]any `json:"canvas"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if in.Name != nil && strings.TrimSpace(*in.Name) != "" {
		n.Name = strings.TrimSpace(*in.Name)
	}
	if in.Canvas != nil {
		n.Canvas = in.Canvas
	}
	if err := s.Store.UpdateNoteBoard(r.Context(), n); err != nil {
		return err
	}
	full, _ := s.Store.NoteBoardByID(r.Context(), n.ID)
	return s.ok(w, full)
}

func (s *Server) deleteNoteBoard(w http.ResponseWriter, r *http.Request) error {
	n, err := s.resolveNoteBoard(r)
	if err != nil {
		return err
	}
	if err := s.Store.DeleteNoteBoard(r.Context(), n.ID); err != nil {
		return err
	}
	return s.ok(w, map[string]any{"ok": true})
}
