package api

import (
	"bytes"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/neurorune/itsaplan/internal/store"
)

// maxAvatarBytes is the upload limit the storage settings advertise.
const maxAvatarBytes = 5 << 20

// isStoredFileKey reports whether an image value is a key in the blob store
// rather than a URL a browser can load directly.
func isStoredFileKey(v string) bool {
	return v != "" && !strings.HasPrefix(v, "/") &&
		!strings.HasPrefix(v, "http://") && !strings.HasPrefix(v, "https://") &&
		!strings.HasPrefix(v, "data:")
}

// setUserImage applies an image sent by a profile update. The browser sends
// back the avatar URL it was shown; the stored storage key is kept so the raw
// avatar route keeps working. An empty value clears the avatar, anything else
// (an external URL or a data URL) is stored as sent.
func setUserImage(u *store.User, image *string) bool {
	if image == nil {
		return false
	}
	v := strings.TrimSpace(*image)
	if v == "" {
		u.Image = nil
		return true
	}
	if store.IsOwnAvatarURL(u.ID, v) {
		return false
	}
	u.Image = &v
	return true
}

// publicUser copies a user with the image normalized for clients. The stored
// value stays the storage key so the raw avatar route keeps working.
func publicUser(u *store.User) *store.User {
	if u == nil {
		return nil
	}
	c := *u
	c.Image = store.AvatarImage(u.ID, u.Image)
	return &c
}

// saveAvatar stores an uploaded image for u and answers with its public URL.
// It is shared by the account avatar and an agent's avatar (its bot user).
func (s *Server) saveAvatar(w http.ResponseWriter, r *http.Request, u *store.User) error {
	if err := r.ParseMultipartForm(maxAvatarBytes + (1 << 20)); err != nil {
		return badRequest("Choose an image up to 5 MB")
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		return badRequest("Choose an image")
	}
	defer file.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(file, head)
	head = head[:n]
	declared := strings.ToLower(header.Header.Get("Content-Type"))
	ext := strings.ToLower(filepath.Ext(header.Filename))
	if strings.Contains(declared, "svg") || ext == ".svg" || bytes.Contains(bytes.ToLower(head), []byte("<svg")) {
		return badRequest("Avatar must be a PNG, JPEG, GIF, WebP or AVIF image")
	}
	detected := http.DetectContentType(head)
	// DetectContentType knows PNG/JPEG/GIF but not WebP/AVIF; the declared type
	// and the extension cover those.
	okType := strings.HasPrefix(detected, "image/") || strings.HasPrefix(declared, "image/") ||
		ext == ".webp" || ext == ".avif"
	if !okType {
		return badRequest("Avatar must be a PNG, JPEG, GIF, WebP or AVIF image")
	}
	key, size, err := s.Storage.Save(io.LimitReader(io.MultiReader(bytes.NewReader(head), file), maxAvatarBytes+1), header.Filename)
	if err != nil {
		return err
	}
	if size > maxAvatarBytes {
		_ = s.Storage.Delete(key)
		return statusErr(http.StatusRequestEntityTooLarge, "Image exceeds the 5 MB limit")
	}
	previous := u.Image
	u.Image = &key
	if err := s.Store.UpdateUser(r.Context(), u); err != nil {
		_ = s.Storage.Delete(key)
		return err
	}
	if previous != nil && isStoredFileKey(*previous) && *previous != key {
		_ = s.Storage.Delete(*previous)
	}
	url := store.AvatarURL(u.ID)
	return s.ok(w, map[string]any{"image": url, "url": url})
}

// clearAvatar removes u's stored avatar bytes and image.
func (s *Server) clearAvatar(r *http.Request, u *store.User) error {
	if u.Image != nil && isStoredFileKey(*u.Image) {
		_ = s.Storage.Delete(*u.Image)
	}
	u.Image = nil
	return s.Store.UpdateUser(r.Context(), u)
}
