package scanner_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

func TestScan_returnsFileInfo(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "hello")
	writeFile(t, filepath.Join(dir, "b.txt"), "world")

	files, err := scanner.Scan(dir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("expected 2 files, got %d", len(files))
	}
}

func TestScan_hashesCorrectly(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "hello")
	writeFile(t, filepath.Join(dir, "b.txt"), "hello") // same content = same hash

	files, err := scanner.Scan(dir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if files[0].Hash != files[1].Hash {
		t.Errorf("expected equal hashes for equal content, got %s and %s", files[0].Hash, files[1].Hash)
	}
}

func TestScan_nonRecursive(t *testing.T) {
	dir := t.TempDir()
	sub := filepath.Join(dir, "sub")
	os.MkdirAll(sub, 0755)
	writeFile(t, filepath.Join(dir, "a.txt"), "top")
	writeFile(t, filepath.Join(sub, "b.txt"), "nested")

	files, err := scanner.Scan(dir, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file (non-recursive), got %d", len(files))
	}
	if files[0].Path != filepath.Join(dir, "a.txt") {
		t.Errorf("unexpected file: %s", files[0].Path)
	}
}

func TestScan_skipsUnreadableFile(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("root can read any file")
	}
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "readable.txt"), "ok")
	unreadable := filepath.Join(dir, "locked.txt")
	writeFile(t, unreadable, "secret")
	os.Chmod(unreadable, 0000)
	defer os.Chmod(unreadable, 0644)

	files, err := scanner.Scan(dir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 readable file, got %d", len(files))
	}
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
}
