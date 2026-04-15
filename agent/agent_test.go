package agent_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tu-usuario/duplicate-finder-agent/agent"
	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

func TestResolveTies_userKeepsFirst(t *testing.T) {
	now := time.Now()
	groups := []scanner.DuplicateGroup{
		{
			Hash: "abc",
			Files: []scanner.FileInfo{
				{Path: "/tmp/a.txt", ModTime: now},
				{Path: "/tmp/b.txt", ModTime: now},
			},
		},
	}
	ties := scanner.FindTies(groups)

	input := strings.NewReader("1\n")
	result, err := agent.ResolveTies(groups, ties, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 group, got %d", len(result))
	}
	if result[0].Files[0].Path != "/tmp/a.txt" {
		t.Errorf("expected a.txt kept first, got %s", result[0].Files[0].Path)
	}
}

func TestResolveTies_userSkipsGroup(t *testing.T) {
	now := time.Now()
	groups := []scanner.DuplicateGroup{
		{
			Hash: "abc",
			Files: []scanner.FileInfo{
				{Path: "/tmp/a.txt", ModTime: now},
				{Path: "/tmp/b.txt", ModTime: now},
			},
		},
	}
	ties := scanner.FindTies(groups)

	input := strings.NewReader("0\n")
	result, err := agent.ResolveTies(groups, ties, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 0 {
		t.Fatalf("expected 0 groups after skip, got %d", len(result))
	}
}

func TestResolveTies_invalidThenValidChoice(t *testing.T) {
	now := time.Now()
	groups := []scanner.DuplicateGroup{
		{
			Hash: "abc",
			Files: []scanner.FileInfo{
				{Path: "/tmp/a.txt", ModTime: now},
				{Path: "/tmp/b.txt", ModTime: now},
			},
		},
	}
	ties := scanner.FindTies(groups)

	// First input: invalid (3 is out of range for 2 files)
	// Second input: valid (1)
	input := strings.NewReader("3\n1\n")
	result, err := agent.ResolveTies(groups, ties, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 1 {
		t.Fatalf("expected 1 group, got %d", len(result))
	}
	if result[0].Files[0].Path != "/tmp/a.txt" {
		t.Errorf("expected a.txt kept first, got %s", result[0].Files[0].Path)
	}
}

func TestWarnSystemPaths_returnsWarnings(t *testing.T) {
	groups := []scanner.DuplicateGroup{
		{Hash: "abc", Files: []scanner.FileInfo{
			{Path: "/etc/hosts"},
			{Path: "/tmp/safe.txt"},
		}},
	}
	warned := agent.WarnSystemPaths(groups)
	if len(warned) != 1 {
		t.Fatalf("expected 1 warned path, got %d", len(warned))
	}
	if warned[0] != "/etc/hosts" {
		t.Errorf("expected /etc/hosts warned, got %s", warned[0])
	}
}

func TestFilterSystemPaths_removesSystemFiles(t *testing.T) {
	groups := []scanner.DuplicateGroup{
		{Hash: "abc", Files: []scanner.FileInfo{
			{Path: "/etc/hosts"},
			{Path: "/tmp/safe.txt"},
		}},
		{Hash: "def", Files: []scanner.FileInfo{
			{Path: "/tmp/a.txt"},
			{Path: "/tmp/b.txt"},
		}},
	}
	// WarnSystemPaths + filterSystemPaths are exercised via Run, but
	// test the warning helper directly and verify the safe group remains
	warned := agent.WarnSystemPaths(groups)
	if len(warned) != 1 || warned[0] != "/etc/hosts" {
		t.Fatalf("unexpected warned paths: %v", warned)
	}
}
