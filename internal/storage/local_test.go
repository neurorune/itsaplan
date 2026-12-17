package storage

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

func TestValidKeyAndExtensions(t *testing.T) {
	store, err := NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"photo.png", "doc.pdf", "note.txt", "pic.JPEG", "anim.webp", "scan.gif"} {
		key, n, err := store.Save(strings.NewReader("hello"), name)
		if err != nil {
			t.Fatalf("save %s: %v", name, err)
		}
		if n != 5 {
			t.Fatalf("size %d want 5", n)
		}
		if !ValidKey(key) {
			t.Fatalf("generated key %q rejected", key)
		}
		if !strings.HasPrefix(key[32:], ".") {
			t.Fatalf("extension lost from key %q", key)
		}
		f, _, err := store.Open(key)
		if err != nil {
			t.Fatalf("open %s: %v", key, err)
		}
		data, _ := io.ReadAll(f)
		f.Close()
		if string(data) != "hello" {
			t.Fatalf("content mismatch %q", data)
		}
	}
	for _, bad := range []string{"../etc/passwd", "abc/def", "abc\\def", "abc\x00def", "..", "a..b", "", "abc", strings.Repeat("a", 81)} {
		if ValidKey(bad) {
			t.Errorf("bad key accepted: %q", bad)
		}
	}
}

func TestSaveLimitedEnforcesLimitAndCleansUp(t *testing.T) {
	dir := t.TempDir()
	store, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.SaveLimited(strings.NewReader("0123456789"), "a.txt", 5); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		sub, _ := os.ReadDir(dir + string(os.PathSeparator) + e.Name())
		if len(sub) != 0 {
			t.Fatalf("partial upload left behind in %s", e.Name())
		}
	}
	key, n, err := store.SaveLimited(strings.NewReader("12345"), "a.txt", 5)
	if err != nil || n != 5 || key == "" {
		t.Fatalf("limit boundary failed: key=%q n=%d err=%v", key, n, err)
	}
}
