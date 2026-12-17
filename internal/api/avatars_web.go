package api

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// ---------------- team and workspace avatars ----------------

func (s *Server) registerOrgAvatars(mux *http.ServeMux) {
	mux.HandleFunc("POST /teams/{teamId}/avatar", s.h(s.uploadTeamAvatar))
	mux.HandleFunc("DELETE /teams/{teamId}/avatar", s.h(s.deleteTeamAvatar))
	mux.HandleFunc("POST /workspaces/{workspaceId}/avatar", s.h(s.uploadWorkspaceAvatar))
	mux.HandleFunc("DELETE /workspaces/{workspaceId}/avatar", s.h(s.deleteWorkspaceAvatar))
}

// orgAvatarURL is the public URL of a stored team or workspace avatar.
func orgAvatarURL(kind string, id int, image *string) *string {
	if image == nil || *image == "" {
		return nil
	}
	v := *image
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") ||
		strings.HasPrefix(v, "data:") || strings.HasPrefix(v, "/") {
		return image
	}
	url := "/avatars/" + kind + "-" + strconv.Itoa(id) + "/raw"
	return &url
}

// saveAvatarUpload reads the multipart "file" field and stores it.
func (s *Server) saveAvatarUpload(r *http.Request) (string, error) {
	if err := r.ParseMultipartForm(maxAvatarBytes + (1 << 20)); err != nil {
		return "", badRequest("Choose an image up to 5 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return "", badRequest("Choose an image")
	}
	defer file.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	declared := strings.ToLower(header.Header.Get("Content-Type"))
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if strings.Contains(declared, "svg") || ext == ".svg" || bytes.Contains(bytes.ToLower(head), []byte("<svg")) {
		return "", badRequest("Avatar must be a PNG, JPEG, GIF, WebP or AVIF image")
	}
	detected := http.DetectContentType(head)
	okType := strings.HasPrefix(detected, "image/") || strings.HasPrefix(declared, "image/") ||
		ext == ".webp" || ext == ".avif"
	if !okType {
		return "", badRequest("Avatar must be a PNG, JPEG, GIF, WebP or AVIF image")
	}
	key, size, err := s.Storage.Save(io.LimitReader(io.MultiReader(bytes.NewReader(head), file), maxAvatarBytes+1), header.Filename)
	if err != nil {
		return "", err
	}
	if size > maxAvatarBytes {
		_ = s.Storage.Delete(key)
		return "", statusErr(http.StatusRequestEntityTooLarge, "Image exceeds the 5 MB limit")
	}
	return key, nil
}

func (s *Server) orgAvatarImage(ctx context.Context, kind string, id int) *string {
	var image *string
	switch kind {
	case "team":
		_ = s.Store.Pool.QueryRow(ctx, `SELECT image FROM team WHERE id=$1`, id).Scan(&image)
	case "workspace":
		_ = s.Store.Pool.QueryRow(ctx, `SELECT image FROM workspace WHERE id=$1`, id).Scan(&image)
	}
	return image
}

func (s *Server) uploadTeamAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can change the team avatar")
	}
	key, err := s.saveAvatarUpload(r)
	if err != nil {
		return err
	}
	previous := s.orgAvatarImage(r.Context(), "team", id)
	if _, err := s.Store.Pool.Exec(r.Context(), `UPDATE team SET image=$2 WHERE id=$1`, id, key); err != nil {
		_ = s.Storage.Delete(key)
		return err
	}
	if previous != nil && isStoredFileKey(*previous) {
		_ = s.Storage.Delete(*previous)
	}
	return s.ok(w, map[string]any{"image": "/avatars/team-" + strconv.Itoa(id) + "/raw"})
}

func (s *Server) deleteTeamAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	id, err := pathInt(r, "teamId")
	if err != nil {
		return err
	}
	t, _, err := s.team(r, id)
	if err != nil {
		return err
	}
	if !s.canManageTeam(r, u, t) {
		return forbidden("Only team managers can change the team avatar")
	}
	previous := s.orgAvatarImage(r.Context(), "team", id)
	if _, err := s.Store.Pool.Exec(r.Context(), `UPDATE team SET image=NULL WHERE id=$1`, id); err != nil {
		return err
	}
	if previous != nil && isStoredFileKey(*previous) {
		_ = s.Storage.Delete(*previous)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) uploadWorkspaceAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace managers can change the workspace avatar")
	}
	key, err := s.saveAvatarUpload(r)
	if err != nil {
		return err
	}
	previous := s.orgAvatarImage(r.Context(), "workspace", ws.ID)
	if _, err := s.Store.Pool.Exec(r.Context(), `UPDATE workspace SET image=$2 WHERE id=$1`, ws.ID, key); err != nil {
		_ = s.Storage.Delete(key)
		return err
	}
	if previous != nil && isStoredFileKey(*previous) {
		_ = s.Storage.Delete(*previous)
	}
	return s.ok(w, map[string]any{"image": "/avatars/workspace-" + strconv.Itoa(ws.ID) + "/raw"})
}

func (s *Server) deleteWorkspaceAvatar(w http.ResponseWriter, r *http.Request) error {
	u, err := s.requireUser(r)
	if err != nil {
		return err
	}
	ws, err := s.workspaceRef(r)
	if err != nil {
		return notFound("Workspace not found")
	}
	if !s.canAdminWorkspace(r, u, ws) {
		return forbidden("Only workspace managers can change the workspace avatar")
	}
	previous := s.orgAvatarImage(r.Context(), "workspace", ws.ID)
	if _, err := s.Store.Pool.Exec(r.Context(), `UPDATE workspace SET image=NULL WHERE id=$1`, ws.ID); err != nil {
		return err
	}
	if previous != nil && isStoredFileKey(*previous) {
		_ = s.Storage.Delete(*previous)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// serveOrgAvatar serves "/avatars/team-<id>/raw" and "/avatars/workspace-<id>/raw".
// It reports whether it handled the request.
func (s *Server) serveOrgAvatar(w http.ResponseWriter, r *http.Request, id string) bool {
	kind := ""
	num := ""
	switch {
	case strings.HasPrefix(id, "team-"):
		kind, num = "team", strings.TrimPrefix(id, "team-")
	case strings.HasPrefix(id, "workspace-"):
		kind, num = "workspace", strings.TrimPrefix(id, "workspace-")
	default:
		return false
	}
	n, err := strconv.Atoi(num)
	if err != nil {
		return false
	}
	image := s.orgAvatarImage(r.Context(), kind, n)
	if image == nil || *image == "" {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return true
	}
	v := *image
	if strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") || strings.HasPrefix(v, "data:") {
		http.Redirect(w, r, v, http.StatusFound)
		return true
	}
	if strings.HasPrefix(v, "/") {
		if v == r.URL.Path || strings.HasPrefix(v, "/avatars/"+id+"/") {
			http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
			return true
		}
		http.Redirect(w, r, v, http.StatusFound)
		return true
	}
	f, ct, err := s.Storage.Open(v)
	if err != nil {
		http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
		return true
	}
	defer f.Close()
	if ct == "" || ct == "application/octet-stream" {
		head := make([]byte, 512)
		n, _ := io.ReadFull(f, head)
		ct = http.DetectContentType(head[:n])
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			http.Redirect(w, r, "/static/avatar.svg", http.StatusFound)
			return true
		}
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "private, max-age=0, must-revalidate")
	http.ServeContent(w, r, "avatar", time.Now(), f)
	return true
}
