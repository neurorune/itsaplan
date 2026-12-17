package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/neurorune/itsaplan/internal/store"
)

func (s *Server) registerFavoritesWeb(mux *http.ServeMux) {
	mux.HandleFunc("GET /workspaces/{workspaceId}/favorites", s.h(s.webListFavorites))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/favorites", s.h(s.webClearFavorites))
	mux.HandleFunc("PUT /workspaces/{workspaceId}/favorites/layout", s.h(s.webArrangeFavorites))
	mux.HandleFunc("POST /workspaces/{workspaceId}/favorites/folders", s.h(s.webCreateFavoriteFolder))
	mux.HandleFunc("PATCH /favorites/folders/{folderId}", s.h(s.webRenameFavoriteFolder))
	mux.HandleFunc("DELETE /favorites/folders/{folderId}", s.h(s.webDeleteFavoriteFolder))
}

// webFavoriteWorkspace resolves the workspace and caller of a favorites route.
func (s *Server) webFavoriteWorkspace(r *http.Request) (*store.Workspace, *store.User, error) {
	u, err := s.requireUser(r)
	if err != nil {
		return nil, nil, err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return nil, nil, notFound("Workspace not found")
	}
	if !s.canAccessWorkspace(r, u, ws) {
		return nil, nil, notFound("Workspace not found")
	}
	return ws, u, nil
}

func teamRefOf(t *store.Team) string {
	if t == nil {
		return ""
	}
	if t.Slug != "" {
		return t.Slug
	}
	return strconv.Itoa(t.ID)
}

// favoriteTarget resolves what a favorite marks, or reports that it is gone.
func (s *Server) favoriteTarget(r *http.Request, u *store.User, row store.FavoriteRow) (map[string]any, bool) {
	switch {
	case row.IssueID != nil:
		x, err := s.Store.IssueByID(r.Context(), *row.IssueID)
		if err != nil {
			return nil, false
		}
		p, err := s.Store.ProjectByID(r.Context(), x.ProjectID)
		if err != nil {
			return nil, false
		}
		t, _ := s.Store.TeamByID(r.Context(), p.TeamID)
		color := "#9aa0aa"
		if col, err := s.Store.ColumnByID(r.Context(), x.ColumnID); err == nil && col.Color != "" {
			color = col.Color
		}
		return map[string]any{
			"kind": "issue", "id": x.ID, "title": x.Title, "identifier": x.Key,
			"sequenceNumber": x.SequenceNumber, "projectRef": teamRefOf(t) + "." + p.Key,
			"stateType": x.StateType, "color": color, "archived": x.ArchivedAt != nil,
		}, true
	case row.BoardID != nil:
		b, err := s.Store.BoardByID(r.Context(), *row.BoardID, u.ID)
		if err != nil {
			return nil, false
		}
		return map[string]any{"kind": "board", "id": b.ID, "title": b.Name, "icon": b.Icon}, true
	case row.InitiativeID != nil:
		x, err := s.Store.InitiativeByID(r.Context(), *row.InitiativeID)
		if err != nil {
			return nil, false
		}
		return map[string]any{"kind": "initiative", "id": x.ID, "title": x.Title}, true
	case row.ViewID != nil:
		v, err := s.Store.ViewByID(r.Context(), *row.ViewID)
		if err != nil {
			return nil, false
		}
		p, err := s.Store.ProjectByID(r.Context(), v.ProjectID)
		if err != nil {
			return nil, false
		}
		t, _ := s.Store.TeamByID(r.Context(), p.TeamID)
		return map[string]any{
			"kind": "view", "id": v.ID, "title": v.Name, "icon": v.Icon,
			"projectRef": teamRefOf(t) + "." + p.Key,
		}, true
	case row.DocumentID != nil:
		d, err := s.Store.DocumentByID(r.Context(), *row.DocumentID)
		if err != nil {
			return nil, false
		}
		var projectRef, teamRef any
		if p, err := s.Store.ProjectByID(r.Context(), d.ProjectID); err == nil {
			if t, err := s.Store.TeamByID(r.Context(), p.TeamID); err == nil {
				teamRef = teamRefOf(t)
				projectRef = teamRefOf(t) + "." + p.Key
			}
		}
		return map[string]any{
			"kind": "document", "id": d.ID, "title": d.Title, "icon": d.Icon,
			"projectRef": projectRef, "teamRef": teamRef,
		}, true
	}
	return nil, false
}

// webFavoriteEntries builds the FavoriteEntry list of a workspace.
func (s *Server) webFavoriteEntries(r *http.Request, u *store.User, workspaceID int) ([]map[string]any, error) {
	if err := s.Store.SyncFavorites(r.Context(), u.ID, workspaceID); err != nil {
		return nil, err
	}
	rows, err := s.Store.FavoritesForUser(r.Context(), u.ID, workspaceID)
	if err != nil {
		return nil, err
	}
	folders, err := s.Store.FavoriteFoldersForUser(r.Context(), u.ID, workspaceID)
	if err != nil {
		return nil, err
	}
	targets := map[int]map[string]any{}
	for _, row := range rows {
		if target, ok := s.favoriteTarget(r, u, row); ok {
			targets[row.ID] = target
		}
	}
	item := func(id int) []map[string]any {
		if target, ok := targets[id]; ok {
			return []map[string]any{{"id": id, "target": target}}
		}
		return nil
	}
	type topEntry struct {
		kind     string
		id       int
		position int
	}
	top := []topEntry{}
	for _, f := range folders {
		top = append(top, topEntry{"folder", f.ID, f.Position})
	}
	for _, row := range rows {
		if row.FolderID == nil {
			top = append(top, topEntry{"favorite", row.ID, row.Position})
		}
	}
	for i := 0; i < len(top); i++ {
		for j := i + 1; j < len(top); j++ {
			if top[j].position < top[i].position || (top[j].position == top[i].position && top[j].id < top[i].id) {
				top[i], top[j] = top[j], top[i]
			}
		}
	}
	out := []map[string]any{}
	for _, entry := range top {
		if entry.kind == "favorite" {
			for _, it := range item(entry.id) {
				out = append(out, map[string]any{"type": "favorite", "id": it["id"], "target": it["target"]})
			}
			continue
		}
		name := ""
		for _, f := range folders {
			if f.ID == entry.id {
				name = f.Name
			}
		}
		inside := []map[string]any{}
		for _, row := range rows {
			if row.FolderID != nil && *row.FolderID == entry.id {
				inside = append(inside, item(row.ID)...)
			}
		}
		out = append(out, map[string]any{"type": "folder", "id": entry.id, "name": name, "favorites": inside})
	}
	return out, nil
}

func (s *Server) webListFavorites(w http.ResponseWriter, r *http.Request) error {
	ws, u, err := s.webFavoriteWorkspace(r)
	if err != nil {
		return err
	}
	entries, err := s.webFavoriteEntries(r, u, ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, entries)
}

func (s *Server) webClearFavorites(w http.ResponseWriter, r *http.Request) error {
	ws, u, err := s.webFavoriteWorkspace(r)
	if err != nil {
		return err
	}
	if err := s.Store.ClearFavorites(r.Context(), u.ID, ws.ID); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) webArrangeFavorites(w http.ResponseWriter, r *http.Request) error {
	ws, u, err := s.webFavoriteWorkspace(r)
	if err != nil {
		return err
	}
	var in struct {
		Entries []struct {
			Type        string `json:"type"`
			ID          int    `json:"id"`
			FavoriteIDs []int  `json:"favoriteIds"`
		} `json:"entries"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	for position, entry := range in.Entries {
		switch entry.Type {
		case "favorite":
			if f, err := s.Store.FavoriteByID(r.Context(), entry.ID, u.ID); err == nil && f.WorkspaceID == ws.ID {
				if err := s.Store.SetFavoritePlace(r.Context(), entry.ID, nil, position); err != nil {
					return err
				}
			}
		case "folder":
			if f, err := s.Store.FavoriteFolderByID(r.Context(), entry.ID, u.ID); err == nil && f.WorkspaceID == ws.ID {
				if err := s.Store.SetFavoriteFolderPosition(r.Context(), entry.ID, position); err != nil {
					return err
				}
				folderID := entry.ID
				for inside, favoriteID := range entry.FavoriteIDs {
					if fav, err := s.Store.FavoriteByID(r.Context(), favoriteID, u.ID); err == nil && fav.WorkspaceID == ws.ID {
						if err := s.Store.SetFavoritePlace(r.Context(), favoriteID, &folderID, inside); err != nil {
							return err
						}
					}
				}
			}
		}
	}
	entries, err := s.webFavoriteEntries(r, u, ws.ID)
	if err != nil {
		return err
	}
	return s.ok(w, entries)
}

func (s *Server) webCreateFavoriteFolder(w http.ResponseWriter, r *http.Request) error {
	ws, u, err := s.webFavoriteWorkspace(r)
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if name := strings.TrimSpace(in.Name); name == "" {
		return badRequest("A folder needs a name")
	} else {
		in.Name = name
	}
	folder, err := s.Store.CreateFavoriteFolder(r.Context(), u.ID, ws.ID, in.Name)
	if err != nil {
		return err
	}
	return s.created(w, map[string]any{"id": folder.ID, "name": folder.Name})
}

func (s *Server) webRenameFavoriteFolder(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "folderId")
	if err != nil {
		return err
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &in); err != nil {
		return err
	}
	if strings.TrimSpace(in.Name) == "" {
		return badRequest("A folder needs a name")
	}
	folder, err := s.Store.RenameFavoriteFolder(r.Context(), id, u.ID, strings.TrimSpace(in.Name))
	if err != nil {
		return notFound("Folder not found")
	}
	return s.ok(w, map[string]any{"id": folder.ID, "name": folder.Name})
}

func (s *Server) webDeleteFavoriteFolder(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "folderId")
	if err != nil {
		return err
	}
	if err := s.Store.DeleteFavoriteFolder(r.Context(), id, u.ID); err != nil {
		return notFound("Folder not found")
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
