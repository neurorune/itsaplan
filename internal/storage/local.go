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
	Open(key string) (io.ReadSeekCloser, string, error)
	Delete(key string) error
	Size(key string) (int64, error)
}

// LimitedBlobStore is an optional extension implemented by both Local and S3.
// Callers that enforce a size limit can type-assert to this interface.
type LimitedBlobStore interface {
	BlobStore
	SaveLimited(src io.Reader, filename string, maxBytes int64) (string, int64, error)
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
	if !validKey(key) {
		return "", 0, errors.New("could not generate a valid storage key")
	}
	root, err := l.root()
	if err != nil {
		return "", 0, err
	}
	dir := filepath.Join(root, key[:2])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", 0, err
	}
	dstPath := filepath.Join(dir, key)
	if !withinRoot(root, dstPath) {
		return "", 0, errors.New("invalid storage key")
	}
	dst, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o644)
	if err != nil {
		return "", 0, err
	}
	reader := src
	if maxBytes > 0 {
		reader = io.LimitReader(src, maxBytes+1)
	}
	n, copyErr := io.Copy(dst, reader)
	closeErr := dst.Close()
	if copyErr != nil {
		_ = os.Remove(dstPath)
		return "", 0, copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dstPath)
		return "", 0, closeErr
	}
	if maxBytes > 0 && n > maxBytes {
		_ = os.Remove(dstPath)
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
	// A normal extension is at most ".docx" (or ".jpeg"/".webp"); refuse
	// anything long or containing path/control characters.
	if len(ext) < 2 || len(ext) > 13 || strings.ContainsAny(ext, "/\\\x00") {
		return ""
	}
	for i, r := range ext {
		if i == 0 && r == '.' {
			continue
		}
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
	// Recheck the opened file's real path so a symlink swapped in after path()
	// cannot escape the storage root.
	if eval, err := filepath.EvalSymlinks(path); err == nil {
		if rootEval, rerr := l.evalRoot(); rerr == nil && !withinRoot(rootEval, eval) {
			_ = f.Close()
			return nil, "", errors.New("invalid storage key")
		}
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
	fi, err := os.Lstat(path)
	if err != nil {
		return 0, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return 0, errors.New("invalid storage key")
	}
	return fi.Size(), nil
}

func (l *Local) root() (string, error) {
	abs, err := filepath.Abs(l.Dir)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

func (l *Local) evalRoot() (string, error) {
	root, err := l.root()
	if err != nil {
		return "", err
	}
	eval, err := filepath.EvalSymlinks(root)
	if err != nil {
		return root, nil
	}
	return filepath.Clean(eval), nil
}

// path validates key and ensures the resolved file stays under Dir, including
// when the shard directory or the file itself is a symlink.
func (l *Local) path(key string) (string, error) {
	if !validKey(key) {
		return "", errors.New("invalid storage key")
	}
	root, err := l.root()
	if err != nil {
		return "", err
	}
	path := filepath.Join(root, key[:2], key)
	if !withinRoot(root, path) {
		return "", errors.New("invalid storage key")
	}
	rootEval, rerr := l.evalRoot()
	if rerr != nil {
		return "", rerr
	}
	parentEval, perr := filepath.EvalSymlinks(filepath.Dir(path))
	if perr == nil {
		if !withinRoot(rootEval, filepath.Join(parentEval, key)) {
			return "", errors.New("invalid storage key")
		}
	} else if !os.IsNotExist(perr) {
		return "", errors.New("invalid storage key")
	}
	if fi, err := os.Lstat(path); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return "", errors.New("invalid storage key")
		}
		if eval, err := filepath.EvalSymlinks(path); err == nil && !withinRoot(rootEval, eval) {
			return "", errors.New("invalid storage key")
		}
	} else if err != nil && !os.IsNotExist(err) {
		return "", err
	}
	return path, nil
}

func withinRoot(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	if err != nil || filepath.IsAbs(rel) {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && rel != ""
}

func validKey(key string) bool {
	if len(key) < 4 || len(key) > 80 {
		return false
	}
	if strings.ContainsAny(key, "/\\\x00") || strings.Contains(key, "..") {
		return false
	}
	if key[0] == '.' || key[len(key)-1] == '.' {
		return false
	}
	parts := strings.Split(key, ".")
	if len(parts) == 0 {
		return false
	}
	for i, part := range parts {
		if part == "" {
			return false
		}
		if i == len(parts)-1 && len(parts) > 1 && len(part) > 12 {
			return false
		}
		for _, r := range part {
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
				continue
			}
			return false
		}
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
