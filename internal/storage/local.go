// Package storage stores uploads on the local filesystem or an S3-compatible
// object store (RustFS, MinIO, AWS S3).
package storage

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
)

// ErrTooLarge is returned by SaveLimited when the input exceeds the limit.
var ErrTooLarge = errors.New("file exceeds maximum upload size")

// BlobStore is implemented by Local and S3 so the API can swap backends.
type BlobStore interface {
	Save(src io.Reader, filename string) (string, int64, error)
	SaveLimited(src io.Reader, filename string, maxBytes int64) (string, int64, error)
	Open(key string) (io.ReadSeekCloser, string, error)
	Delete(key string) error
	Size(key string) (int64, error)
}

// Local is a filesystem-backed blob store rooted at Dir.
type Local struct {
	Dir string
}

// NewLocal ensures the root exists.
func NewLocal(dir string) (*Local, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Local{Dir: dir}, nil
}

// Save writes src under a random key and returns that key and the byte count.
func (l *Local) Save(src io.Reader, filename string) (string, int64, error) {
	return l.SaveLimited(src, filename, 0)
}

// SaveLimited writes src up to maxBytes (0 means unlimited), removing the
// partial file when the limit is exceeded or the read fails.
func (l *Local) SaveLimited(src io.Reader, filename string, maxBytes int64) (string, int64, error) {
	ext := safeExtension(filename)
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		return "", 0, err
	}
	key := hex.EncodeToString(buf) + ext
	dir := filepath.Join(l.Dir, key[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	dst, err := os.OpenFile(filepath.Join(dir, key), os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, err
	}
	defer dst.Close()
	reader := src
	if maxBytes > 0 {
		reader = io.LimitReader(src, maxBytes+1)
	}
	n, err := io.Copy(dst, reader)
	if err != nil {
		os.Remove(dst.Name())
		return "", 0, err
	}
	if maxBytes > 0 && n > maxBytes {
		os.Remove(dst.Name())
		return "", 0, ErrTooLarge
	}
	return key, n, nil
}

func safeExtension(filename string) string {
	base := strings.ReplaceAll(filename, "\\", "/")
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	ext := strings.ToLower(filepath.Ext(base))
	if len(ext) > 12 || strings.ContainsAny(ext, "/\\\x00") {
		return ""
	}
	for _, r := range ext {
		if r == '.' || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
			continue
		}
		return ""
	}
	return ext
}

// Open returns a reader for a stored key.
func (l *Local) Open(key string) (io.ReadSeekCloser, string, error) {
	path, err := l.path(key)
	if err != nil {
		return nil, "", err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	ct := mime.TypeByExtension(filepath.Ext(key))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return f, ct, nil
}

// Delete removes a key.
func (l *Local) Delete(key string) error {
	path, err := l.path(key)
	if err != nil {
		return err
	}
	return os.Remove(path)
}

// Size returns the stored byte size.
func (l *Local) Size(key string) (int64, error) {
	path, err := l.path(key)
	if err != nil {
		return 0, err
	}
	fi, err := os.Stat(path)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// path validates key and ensures the resolved file stays under Dir.
func (l *Local) path(key string) (string, error) {
	if !validKey(key) {
		return "", errors.New("invalid storage key")
	}
	root := filepath.Clean(l.Dir)
	path := filepath.Join(root, key[:2], key)
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", errors.New("invalid storage key")
	}
	return path, nil
}

func validKey(key string) bool {
	if len(key) < 4 || len(key) > 80 {
		return false
	}
	for _, r := range key {
		if !(r == '.' || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	if strings.Contains(key, "..") {
		return false
	}
	return true
}

// ValidKey reports whether key is a safe storage key.
func ValidKey(key string) bool { return validKey(key) }

// SafeFilename strips path components and control characters from a display
// filename, matching upstream's safeAttachmentFilename.
func SafeFilename(input, fallback string) string {
	if fallback == "" {
		fallback = "file"
	}
	base := strings.ReplaceAll(input, "\\", "/")
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	var b strings.Builder
	for _, r := range base {
		if r < 0x20 || r == 0x7f {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if len(out) > 255 {
		// Keep the tail so the extension survives.
		out = out[len(out)-255:]
	}
	if out == "" || out == "." || out == ".." {
		return fallback
	}
	return out
}

// FormatSize is a small helper for error messages.
func FormatSize(n int64) string { return fmt.Sprintf("%d bytes", n) }
