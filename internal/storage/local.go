// Package storage stores uploads on the local filesystem.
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
	ext := strings.ToLower(filepath.Ext(filename))
	if len(ext) > 12 || strings.ContainsAny(ext, "/\\") {
		ext = ""
	}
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
	n, err := io.Copy(dst, src)
	if err != nil {
		os.Remove(dst.Name())
		return "", 0, err
	}
	return key, n, nil
}

// Open returns a reader for a stored key.
func (l *Local) Open(key string) (io.ReadSeekCloser, string, error) {
	if !validKey(key) {
		return nil, "", errors.New("invalid storage key")
	}
	path := filepath.Join(l.Dir, key[:2], key)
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
	if !validKey(key) {
		return errors.New("invalid storage key")
	}
	return os.Remove(filepath.Join(l.Dir, key[:2], key))
}

func validKey(key string) bool {
	if len(key) < 4 || len(key) > 80 {
		return false
	}
	for _, r := range key {
		if !(r == '.' || r == '-' || r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return true
}

// Size returns the stored byte size.
func (l *Local) Size(key string) (int64, error) {
	if !validKey(key) {
		return 0, fmt.Errorf("invalid key")
	}
	fi, err := os.Stat(filepath.Join(l.Dir, key[:2], key))
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}
