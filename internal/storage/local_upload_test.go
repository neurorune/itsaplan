package storage_test

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/neurorune/itsaplan/internal/storage"
)

// commonUploadExtensions are upload types that must round-trip through the
// blob store. Saved keys are hex plus the extension, so key validation has to
// accept the non-hex letters these extensions contain.
var commonUploadExtensions = []string{".png", ".jpg", ".webp", ".pdf", ".txt"}

// unsafeStorageKeys must never be accepted as storage keys.
var unsafeStorageKeys = []string{
	"",
	"abc",
	"..",
	"../etc/passwd",
	`..\..\windows\system32`,
	"/etc/passwd",
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/../../etc/passwd",
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa/evil.png",
	`aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa\evil.png`,
	"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa..png",
	"....",
	"aaaa\x00bbbb.png",
	"aaaa\nbbbb.png",
	`C:\Windows\evil.png`,
	"%2e%2e%2fetc%2fpasswd",
	strings.Repeat("a", 81),
}

func newTempLocal(t *testing.T) *storage.Local {
	t.Helper()
	l, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	return l
}

func TestLocalUploadRoundTripCommonExtensions(t *testing.T) {
	for _, ext := range commonUploadExtensions {
		t.Run(strings.TrimPrefix(ext, "."), func(t *testing.T) {
			l := newTempLocal(t)
			content := []byte("upload body for " + ext)

			key, n, err := l.Save(bytes.NewReader(content), "upload"+ext)
			if err != nil {
				t.Fatalf("Save(%s): %v", ext, err)
			}
			if n != int64(len(content)) {
				t.Fatalf("Save(%s) size = %d, want %d", ext, n, len(content))
			}
			if !strings.HasSuffix(key, ext) {
				t.Fatalf("key %q does not keep extension %q", key, ext)
			}
			if !storage.ValidKey(key) {
				t.Fatalf("ValidKey(%q) = false for a key produced by Save", key)
			}

			f, ct, err := l.Open(key)
			if err != nil {
				t.Fatalf("Open(%q): %v", key, err)
			}
			got, err := io.ReadAll(f)
			if err != nil {
				f.Close()
				t.Fatalf("read %q: %v", key, err)
			}
			if _, err := f.Seek(0, io.SeekStart); err != nil {
				f.Close()
				t.Fatalf("seek %q: %v", key, err)
			}
			again, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				t.Fatalf("re-read %q: %v", key, err)
			}
			if !bytes.Equal(got, content) || !bytes.Equal(again, content) {
				t.Fatalf("Open(%q) returned %q / %q, want %q", key, got, again, content)
			}
			if ct == "" {
				t.Fatalf("Open(%q) returned an empty content type", key)
			}

			size, err := l.Size(key)
			if err != nil {
				t.Fatalf("Size(%q): %v", key, err)
			}
			if size != int64(len(content)) {
				t.Fatalf("Size(%q) = %d, want %d", key, size, len(content))
			}

			if err := l.Delete(key); err != nil {
				t.Fatalf("Delete(%q): %v", key, err)
			}
			if _, _, err := l.Open(key); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("Open after Delete(%q) = %v, want fs.ErrNotExist", key, err)
			}
		})
	}
}

func TestLocalSaveLimitedRoundTripCommonExtensions(t *testing.T) {
	for _, ext := range commonUploadExtensions {
		t.Run(strings.TrimPrefix(ext, "."), func(t *testing.T) {
			l := newTempLocal(t)
			content := []byte("limited body for " + ext)

			key, n, err := l.SaveLimited(bytes.NewReader(content), "limited"+ext, int64(len(content)))
			if err != nil {
				t.Fatalf("SaveLimited(%s): %v", ext, err)
			}
			if n != int64(len(content)) {
				t.Fatalf("SaveLimited(%s) size = %d, want %d", ext, n, len(content))
			}
			if !strings.HasSuffix(key, ext) {
				t.Fatalf("key %q does not keep extension %q", key, ext)
			}
			if !storage.ValidKey(key) {
				t.Fatalf("ValidKey(%q) = false for a key produced by SaveLimited", key)
			}

			f, _, err := l.Open(key)
			if err != nil {
				t.Fatalf("Open(%q): %v", key, err)
			}
			got, err := io.ReadAll(f)
			f.Close()
			if err != nil {
				t.Fatalf("read %q: %v", key, err)
			}
			if !bytes.Equal(got, content) {
				t.Fatalf("Open(%q) returned %q, want %q", key, got, content)
			}

			size, err := l.Size(key)
			if err != nil {
				t.Fatalf("Size(%q): %v", key, err)
			}
			if size != int64(len(content)) {
				t.Fatalf("Size(%q) = %d, want %d", key, size, len(content))
			}

			if err := l.Delete(key); err != nil {
				t.Fatalf("Delete(%q): %v", key, err)
			}
		})
	}
}

func TestValidKeyAcceptsCommonUploadExtensions(t *testing.T) {
	for _, ext := range commonUploadExtensions {
		key := strings.Repeat("a", 32) + ext
		if !storage.ValidKey(key) {
			t.Errorf("ValidKey(%q) = false, want true", key)
		}
	}
}

func TestValidKeyRejectsUnsafeKeys(t *testing.T) {
	for _, key := range unsafeStorageKeys {
		if storage.ValidKey(key) {
			t.Errorf("ValidKey(%q) = true, want false", key)
		}
	}
}

func TestLocalRejectsUnsafeKeys(t *testing.T) {
	root := t.TempDir()
	l, err := storage.NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	sentinel := filepath.Join(filepath.Dir(root), "outside-sentinel.txt")
	if err := os.WriteFile(sentinel, []byte("keep"), 0o644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	t.Cleanup(func() { _ = os.Remove(sentinel) })

	keys := append([]string{filepath.Join("..", "outside-sentinel.txt")}, unsafeStorageKeys...)
	for _, key := range keys {
		if _, _, err := l.Open(key); err == nil {
			t.Errorf("Open(%q) succeeded, want error", key)
		}
		if _, err := l.Size(key); err == nil {
			t.Errorf("Size(%q) succeeded, want error", key)
		}
		if err := l.Delete(key); err == nil {
			t.Errorf("Delete(%q) succeeded, want error", key)
		}
	}
	if _, err := os.Stat(sentinel); err != nil {
		t.Fatalf("file outside the storage root was touched: %v", err)
	}
}

func TestLocalMissingObject(t *testing.T) {
	l := newTempLocal(t)

	// An extension-less filename keeps this test focused on missing objects
	// rather than extension validation.
	key, _, err := l.Save(strings.NewReader("gone"), "note")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if err := l.Delete(key); err != nil {
		t.Fatalf("Delete(%q): %v", key, err)
	}

	if _, _, err := l.Open(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open(%q) = %v, want fs.ErrNotExist", key, err)
	}
	if _, err := l.Size(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Size(%q) = %v, want fs.ErrNotExist", key, err)
	}
	if err := l.Delete(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Delete(%q) = %v, want fs.ErrNotExist", key, err)
	}
}

func TestLocalSaveLimited(t *testing.T) {
	t.Run("zero limit is unlimited", func(t *testing.T) {
		l := newTempLocal(t)
		content := strings.Repeat("x", 1024)
		key, n, err := l.SaveLimited(strings.NewReader(content), "note", 0)
		if err != nil {
			t.Fatalf("SaveLimited: %v", err)
		}
		if n != int64(len(content)) {
			t.Fatalf("size = %d, want %d", n, len(content))
		}
		size, err := l.Size(key)
		if err != nil {
			t.Fatalf("Size: %v", err)
		}
		if size != int64(len(content)) {
			t.Fatalf("stored size = %d, want %d", size, len(content))
		}
	})

	t.Run("exactly at limit", func(t *testing.T) {
		l := newTempLocal(t)
		key, n, err := l.SaveLimited(strings.NewReader("hello"), "note", 5)
		if err != nil {
			t.Fatalf("SaveLimited: %v", err)
		}
		if n != 5 {
			t.Fatalf("size = %d, want 5", n)
		}
		if err := l.Delete(key); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	})

	t.Run("over limit removes the partial file", func(t *testing.T) {
		l := newTempLocal(t)
		_, n, err := l.SaveLimited(strings.NewReader("hello!"), "note", 5)
		if !errors.Is(err, storage.ErrTooLarge) {
			t.Fatalf("SaveLimited error = %v, want ErrTooLarge", err)
		}
		if n != 0 {
			t.Fatalf("size = %d, want 0", n)
		}
		assertNoStoredFiles(t, l.Dir)
	})

	t.Run("read error removes the partial file", func(t *testing.T) {
		l := newTempLocal(t)
		_, _, err := l.SaveLimited(&failingReader{data: []byte("partial"), err: errors.New("boom")}, "note", 0)
		if err == nil {
			t.Fatal("SaveLimited succeeded, want read error")
		}
		assertNoStoredFiles(t, l.Dir)
	})
}

func TestLocalSaveSanitizesFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		wantExt  string
	}{
		{"unix traversal", "../../evil.png", ".png"},
		{"windows traversal", `..\..\evil.JPG`, ".jpg"},
		{"no extension", "README", ""},
		{"invalid extension characters", "weird.p!ng", ""},
		{"overlong extension", "file." + strings.Repeat("x", 20), ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			l := newTempLocal(t)
			key, _, err := l.Save(strings.NewReader("data"), tc.filename)
			if err != nil {
				t.Fatalf("Save(%q): %v", tc.filename, err)
			}
			if !strings.HasSuffix(key, tc.wantExt) {
				t.Fatalf("key %q does not end in %q", key, tc.wantExt)
			}
			if strings.ContainsAny(key, `/\`) {
				t.Fatalf("key %q contains a path separator", key)
			}
			if !storage.ValidKey(key) {
				t.Fatalf("ValidKey(%q) = false for a key produced by Save", key)
			}
		})
	}
}

func assertNoStoredFiles(t *testing.T, dir string) {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %q: %v", dir, err)
	}
	if len(files) != 0 {
		t.Fatalf("storage left %d file(s) behind: %v", len(files), files)
	}
}

// failingReader yields data and then fails, simulating a broken upload stream.
type failingReader struct {
	data []byte
	err  error
}

func (r *failingReader) Read(p []byte) (int, error) {
	if len(r.data) == 0 {
		return 0, r.err
	}
	n := copy(p, r.data)
	r.data = r.data[n:]
	return n, nil
}
