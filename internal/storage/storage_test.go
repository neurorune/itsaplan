package storage

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidKey(t *testing.T) {
	valid := []string{
		"0123456789abcdef0123456789abcdef.png",
		"abcdef0123456789abcdef0123456789.jpg",
		"abcdef0123456789abcdef0123456789.jpeg",
		"abcdef0123456789abcdef0123456789.webp",
		"abcdef0123456789abcdef0123456789.gif",
		"abcdef0123456789abcdef0123456789.pdf",
		"abcdef0123456789abcdef0123456789.txt",
		"abcdef0123456789abcdef0123456789.docx",
		"photo-1_final.PNG",
		"plainkey",
	}
	for _, key := range valid {
		if !ValidKey(key) {
			t.Errorf("ValidKey(%q) = false, want true", key)
		}
	}
	invalid := []string{
		"", "ab", "abc",
		"../secret.png",
		"..",
		"a/../../etc/passwd",
		"a/b.png",
		"a\\b.png",
		"bad\x00.png",
		".hidden.png",
		"trailing.",
		"double..dot.png",
		"space name.png",
		"0123456789abcdef0123456789abcdef..png",
		strings.Repeat("a", 129),
		"0123456789abcdef0123456789abcdef.verylongextension",
	}
	for _, key := range invalid {
		if ValidKey(key) {
			t.Errorf("ValidKey(%q) = true, want false", key)
		}
	}
}

func TestLocalSaveOpenDeleteSize(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("hello storage")
	key, n, err := l.Save(bytes.NewReader(data), "photo.PNG")
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if n != int64(len(data)) {
		t.Fatalf("save size = %d, want %d", n, len(data))
	}
	if !strings.HasSuffix(key, ".png") {
		t.Fatalf("key %q lost extension", key)
	}
	if !ValidKey(key) {
		t.Fatalf("generated key %q is not valid", key)
	}
	rc, ct, err := l.Open(key)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	got, err := io.ReadAll(rc)
	_ = rc.Close()
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("read %q, want %q", got, data)
	}
	if !strings.Contains(ct, "image/png") {
		t.Fatalf("content type = %q, want image/png", ct)
	}
	size, err := l.Size(key)
	if err != nil || size != int64(len(data)) {
		t.Fatalf("size = %d, %v", size, err)
	}
	if err := l.Delete(key); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if _, _, err := l.Open(key); !os.IsNotExist(err) {
		t.Fatalf("open after delete err = %v, want not exist", err)
	}
}

func TestLocalSaveLimitedRemovesPartialFile(t *testing.T) {
	dir := t.TempDir()
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = l.SaveLimited(strings.NewReader("0123456789"), "big.txt", 5)
	if !errors.Is(err, ErrTooLarge) {
		t.Fatalf("err = %v, want ErrTooLarge", err)
	}
	// No partial file should remain anywhere under the upload root.
	var files []string
	_ = filepath.Walk(dir, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr == nil && info != nil && !info.IsDir() {
			files = append(files, path)
		}
		return nil
	})
	if len(files) != 0 {
		t.Fatalf("partial file left behind: %v", files)
	}
	key, n, err := l.SaveLimited(strings.NewReader("12345"), "ok.txt", 5)
	if err != nil || n != 5 || !ValidKey(key) {
		t.Fatalf("exact limit: key=%q n=%d err=%v", key, n, err)
	}
}

func TestLocalRejectsTraversalAndSymlinkEscape(t *testing.T) {
	dir := t.TempDir()
	outside := t.TempDir()
	l, err := NewLocal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("secret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"../secret.txt", "a/../../secret.txt", "..\\secret.txt", "bad\x00.txt"} {
		if _, _, err := l.Open(key); err == nil {
			t.Errorf("Open(%q) succeeded, want error", key)
		}
		if err := l.Delete(key); err == nil {
			t.Errorf("Delete(%q) succeeded, want error", key)
		}
		if _, err := l.Size(key); err == nil {
			t.Errorf("Size(%q) succeeded, want error", key)
		}
	}
	// A symlinked shard directory pointing outside the root must not be followed.
	shard := filepath.Join(dir, "ab")
	if err := os.Symlink(outside, shard); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	key := "ab" + strings.Repeat("c", 30) + ".txt"
	if _, _, err := l.Open(key); err == nil {
		t.Fatal("Open followed a symlinked shard directory outside the root")
	}
}
