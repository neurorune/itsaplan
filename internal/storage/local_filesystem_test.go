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

func newTestLocalStore(t *testing.T) *storage.Local {
	t.Helper()
	l, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	return l
}

func TestNewLocalCreatesRootDirectory(t *testing.T) {
	root := filepath.Join(t.TempDir(), "nested", "uploads")
	if _, err := storage.NewLocal(root); err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	fi, err := os.Stat(root)
	if err != nil {
		t.Fatalf("stat storage root: %v", err)
	}
	if !fi.IsDir() {
		t.Fatalf("storage root %q is not a directory", root)
	}
}

// TestSaveOpenSizeDeleteCommonExtensions covers the full lifecycle for the
// extensions most often uploaded. Keys returned by Save must always be usable
// by Open, Size and Delete.
func TestSaveOpenSizeDeleteCommonExtensions(t *testing.T) {
	contentTypes := map[string]string{
		".png":  "image/png",
		".jpg":  "image/jpeg",
		".webp": "image/webp",
		".pdf":  "application/pdf",
		".txt":  "text/plain",
	}
	for ext, wantType := range contentTypes {
		t.Run(strings.TrimPrefix(ext, "."), func(t *testing.T) {
			l := newTestLocalStore(t)
			content := []byte("itsaplan test payload for " + ext)
			key, n, err := l.Save(bytes.NewReader(content), "attachment"+ext)
			if err != nil {
				t.Fatalf("Save: %v", err)
			}
			if n != int64(len(content)) {
				t.Fatalf("Save byte count = %d, want %d", n, len(content))
			}
			if !strings.HasSuffix(key, ext) {
				t.Fatalf("key %q does not keep extension %q", key, ext)
			}

			rc, ct, err := l.Open(key)
			if err != nil {
				t.Fatalf("Open(%q): %v", key, err)
			}
			got, readErr := io.ReadAll(rc)
			rc.Close()
			if readErr != nil {
				t.Fatalf("read %q: %v", key, readErr)
			}
			if !bytes.Equal(got, content) {
				t.Fatalf("content = %q, want %q", got, content)
			}
			if !strings.HasPrefix(ct, wantType) {
				t.Fatalf("content type = %q, want prefix %q", ct, wantType)
			}

			size, err := l.Size(key)
			if err != nil {
				t.Fatalf("Size(%q): %v", key, err)
			}
			if size != int64(len(content)) {
				t.Fatalf("Size = %d, want %d", size, len(content))
			}

			if err := l.Delete(key); err != nil {
				t.Fatalf("Delete(%q): %v", key, err)
			}
			if _, _, err := l.Open(key); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("Open after Delete = %v, want not-exist", err)
			}
			if _, err := l.Size(key); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("Size after Delete = %v, want not-exist", err)
			}
			if err := l.Delete(key); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("second Delete = %v, want not-exist", err)
			}
		})
	}
}

func TestOpenSupportsSeek(t *testing.T) {
	l := newTestLocalStore(t)
	content := []byte("seekable content")
	key, _, err := l.Save(bytes.NewReader(content), "notes.txt")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	rc, _, err := l.Open(key)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer rc.Close()
	if _, err := io.ReadAll(rc); err != nil {
		t.Fatalf("first read: %v", err)
	}
	if _, err := rc.Seek(0, io.SeekStart); err != nil {
		t.Fatalf("seek: %v", err)
	}
	again, err := io.ReadAll(rc)
	if err != nil {
		t.Fatalf("second read: %v", err)
	}
	if !bytes.Equal(again, content) {
		t.Fatalf("second read = %q, want %q", again, content)
	}
}

func TestSaveLowercasesExtension(t *testing.T) {
	l := newTestLocalStore(t)
	key, _, err := l.Save(strings.NewReader("x"), "Photo.JPG")
	if err != nil {
		t.Fatalf("Save: %v", err)
	}
	if !strings.HasSuffix(key, ".jpg") {
		t.Fatalf("key %q, want lowercase .jpg suffix", key)
	}
}

// TestSaveAlwaysReturnsUsableKey checks filename edge cases: whatever Save
// accepts as an extension, it must not produce a key that Open later rejects.
func TestSaveAlwaysReturnsUsableKey(t *testing.T) {
	filenames := []string{
		"photo.PNG",
		"no-extension",
		"file.verylongextension",
		`windows\path\photo.jpg`,
		"unix/path/photo.webp",
	}
	for _, filename := range filenames {
		t.Run(filename, func(t *testing.T) {
			l := newTestLocalStore(t)
			key, n, err := l.Save(strings.NewReader("payload"), filename)
			if err != nil {
				t.Fatalf("Save(%q): %v", filename, err)
			}
			if strings.ContainsAny(key, `/\`) {
				t.Fatalf("key %q contains a path separator", key)
			}
			rc, _, err := l.Open(key)
			if err != nil {
				t.Fatalf("Open key %q from Save(%q): %v", key, filename, err)
			}
			rc.Close()
			size, err := l.Size(key)
			if err != nil {
				t.Fatalf("Size key %q: %v", key, err)
			}
			if size != n {
				t.Fatalf("Size = %d, want %d", size, n)
			}
			if err := l.Delete(key); err != nil {
				t.Fatalf("Delete key %q: %v", key, err)
			}
		})
	}
}

// limitedSaver mirrors the SaveLimited method from the SQLite edition. Using
// an interface assertion keeps this file compiling on editions that do not
// have it yet; the test skips there instead of failing to build.
type limitedSaver interface {
	SaveLimited(src io.Reader, filename string, maxBytes int64) (string, int64, error)
}

func TestSaveLimitedIfImplemented(t *testing.T) {
	l := newTestLocalStore(t)
	ls, ok := interface{}(l).(limitedSaver)
	if !ok {
		t.Skip("Local has no SaveLimited in this edition")
	}

	content := []byte("0123456789")
	key, n, err := ls.SaveLimited(bytes.NewReader(content), "notes.txt", 4)
	if err == nil {
		t.Fatal("SaveLimited over the limit returned nil error")
	}
	if key != "" || n != 0 {
		t.Fatalf("SaveLimited over the limit = (%q, %d), want empty result", key, n)
	}
	assertNoLeftoverUploadFiles(t, l.Dir)

	key, n, err = ls.SaveLimited(bytes.NewReader(content), "notes.txt", int64(len(content)))
	if err != nil {
		t.Fatalf("SaveLimited at the limit: %v", err)
	}
	if n != int64(len(content)) {
		t.Fatalf("SaveLimited byte count = %d, want %d", n, len(content))
	}
	rc, _, err := l.Open(key)
	if err != nil {
		t.Fatalf("Open key %q saved with a limit: %v", key, err)
	}
	rc.Close()
}

func assertNoLeftoverUploadFiles(t *testing.T, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			t.Errorf("unexpected leftover file %q", path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk storage dir: %v", err)
	}
}

func TestSaveReturnsUniqueKeys(t *testing.T) {
	l := newTestLocalStore(t)
	seen := map[string]bool{}
	for i := 0; i < 20; i++ {
		key, _, err := l.Save(strings.NewReader("x"), "file.txt")
		if err != nil {
			t.Fatalf("Save #%d: %v", i, err)
		}
		if seen[key] {
			t.Fatalf("duplicate key %q", key)
		}
		seen[key] = true
	}
}

func TestDeleteRemovesOnlyTargetKey(t *testing.T) {
	l := newTestLocalStore(t)
	k1, _, err := l.Save(strings.NewReader("one"), "a.png")
	if err != nil {
		t.Fatalf("Save a: %v", err)
	}
	k2, _, err := l.Save(strings.NewReader("two"), "b.png")
	if err != nil {
		t.Fatalf("Save b: %v", err)
	}
	if err := l.Delete(k1); err != nil {
		t.Fatalf("Delete(%q): %v", k1, err)
	}
	if _, _, err := l.Open(k1); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open deleted key = %v, want not-exist", err)
	}
	rc, _, err := l.Open(k2)
	if err != nil {
		t.Fatalf("Open surviving key: %v", err)
	}
	rc.Close()
}

// TestTraversalKeysRejected makes sure a key can never address a file outside
// the storage root. The sentinel file lives where the unchecked path would
// resolve: filepath.Join(root, key[:2], key).
func TestTraversalKeysRejected(t *testing.T) {
	cases := []struct {
		name string
		key  string
	}{
		// key[:2] == ".." climbs out of the root.
		{"parent prefix", "..VICTIM"},
		{"only dots", "...."},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			base := t.TempDir()
			root := filepath.Join(base, "root")
			l, err := storage.NewLocal(root)
			if err != nil {
				t.Fatalf("NewLocal: %v", err)
			}
			victim := filepath.Join(base, tc.key)
			if err := os.WriteFile(victim, []byte("do not touch"), 0o644); err != nil {
				t.Fatalf("create sentinel: %v", err)
			}

			if _, _, err := l.Open(tc.key); err == nil {
				t.Fatalf("Open(%q) succeeded, want error", tc.key)
			}
			if _, err := l.Size(tc.key); err == nil {
				t.Fatalf("Size(%q) succeeded, want error", tc.key)
			}
			if err := l.Delete(tc.key); err == nil {
				t.Fatalf("Delete(%q) succeeded, want error", tc.key)
			}
			if _, err := os.Stat(victim); err != nil {
				t.Fatalf("sentinel outside root was touched: %v", err)
			}
		})
	}
}

// TestInteriorDoubleDotRejected covers keys with ".." after the first two
// characters. They do not escape the root, but they are still not valid keys.
func TestInteriorDoubleDotRejected(t *testing.T) {
	root := t.TempDir()
	l, err := storage.NewLocal(root)
	if err != nil {
		t.Fatalf("NewLocal: %v", err)
	}
	key := "ab..cd"
	target := filepath.Join(root, key[:2], key)
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(target, []byte("existing"), 0o644); err != nil {
		t.Fatalf("create target: %v", err)
	}

	if _, _, err := l.Open(key); err == nil {
		t.Fatalf("Open(%q) succeeded, want error", key)
	}
	if _, err := l.Size(key); err == nil {
		t.Fatalf("Size(%q) succeeded, want error", key)
	}
	if err := l.Delete(key); err == nil {
		t.Fatalf("Delete(%q) succeeded, want error", key)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("target was removed: %v", err)
	}
}

func TestKeysWithPathSeparatorsRejected(t *testing.T) {
	l := newTestLocalStore(t)
	keys := []string{"ab/cd", `ab\cd`, "../abcd", `..\abcd`}
	for _, key := range keys {
		if _, _, err := l.Open(key); err == nil {
			t.Fatalf("Open(%q) succeeded, want error", key)
		}
		if _, err := l.Size(key); err == nil {
			t.Fatalf("Size(%q) succeeded, want error", key)
		}
		if err := l.Delete(key); err == nil {
			t.Fatalf("Delete(%q) succeeded, want error", key)
		}
	}
}

func TestInvalidKeyShapesRejected(t *testing.T) {
	l := newTestLocalStore(t)
	keys := []string{
		"",
		"abc",                   // too short
		strings.Repeat("a", 81), // too long
		"ab cd",                 // space
		"ab$cd",                 // punctuation
		"ab\x00cd",              // NUL
	}
	for _, key := range keys {
		if _, _, err := l.Open(key); err == nil {
			t.Fatalf("Open(%q) succeeded, want error", key)
		}
		if _, err := l.Size(key); err == nil {
			t.Fatalf("Size(%q) succeeded, want error", key)
		}
		if err := l.Delete(key); err == nil {
			t.Fatalf("Delete(%q) succeeded, want error", key)
		}
	}
}

func TestMissingObjectErrors(t *testing.T) {
	l := newTestLocalStore(t)
	key := "0123456789abcdef0123456789abcdef.png"
	if _, _, err := l.Open(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Open missing = %v, want not-exist", err)
	}
	if _, err := l.Size(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Size missing = %v, want not-exist", err)
	}
	if err := l.Delete(key); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Delete missing = %v, want not-exist", err)
	}
}
