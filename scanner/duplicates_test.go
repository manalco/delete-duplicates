package scanner_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

func TestFindDuplicates_groupsByHash(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "a.txt"), "same")
	writeFile(t, filepath.Join(dir, "b.txt"), "same")
	writeFile(t, filepath.Join(dir, "c.txt"), "unique")

	files, err := scanner.Scan(dir, true, false)
	if err != nil {
		t.Fatal(err)
	}
	groups := scanner.FindDuplicates(files)

	if len(groups) != 1 {
		t.Fatalf("expected 1 duplicate group, got %d", len(groups))
	}
	if len(groups[0].Files) != 2 {
		t.Fatalf("expected 2 files in group, got %d", len(groups[0].Files))
	}
}

func TestFindDuplicates_sortedNewestFirst(t *testing.T) {
	now := time.Now()
	older := scanner.FileInfo{Path: "old.txt", ModTime: now.Add(-time.Hour), Hash: "abc"}
	newer := scanner.FileInfo{Path: "new.txt", ModTime: now, Hash: "abc"}

	groups := scanner.FindDuplicates([]scanner.FileInfo{older, newer})
	if len(groups) != 1 {
		t.Fatal("expected 1 group")
	}
	if groups[0].Files[0].Path != "new.txt" {
		t.Errorf("expected newest first, got %s", groups[0].Files[0].Path)
	}
}

func TestFindDuplicates_noSingles(t *testing.T) {
	files := []scanner.FileInfo{
		{Path: "a.txt", Hash: "aaa"},
		{Path: "b.txt", Hash: "bbb"},
	}
	groups := scanner.FindDuplicates(files)
	if len(groups) != 0 {
		t.Fatalf("expected 0 groups for unique files, got %d", len(groups))
	}
}

func TestFindTies_detectsSameMtime(t *testing.T) {
	now := time.Now()
	groups := []scanner.DuplicateGroup{
		{
			Hash: "abc",
			Files: []scanner.FileInfo{
				{Path: "a.txt", ModTime: now},
				{Path: "b.txt", ModTime: now},
			},
		},
		{
			Hash: "def",
			Files: []scanner.FileInfo{
				{Path: "c.txt", ModTime: now},
				{Path: "d.txt", ModTime: now.Add(-time.Hour)},
			},
		},
	}
	ties := scanner.FindTies(groups)
	if len(ties) != 1 {
		t.Fatalf("expected 1 tie, got %d", len(ties))
	}
	if ties[0].Hash != "abc" {
		t.Errorf("expected tie in group abc, got %s", ties[0].Hash)
	}
}
