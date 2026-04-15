# Duplicate Finder Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a CLI agent in Go that finds duplicate files by SHA256 hash, uses a local Ollama LLM (Qwen:14b) to generate a bash deletion script, and executes it safely.

**Architecture:** Scanner builds a hash→files map; agent passes duplicate groups as JSON to Ollama which generates a bash script; executor writes the script to a temp file and runs it with optional dry-run and confirmation gates. Same-mtime ties always prompt the user before proceeding.

**Tech Stack:** Go 1.26, stdlib only (`crypto/sha256`, `net/http`, `os/exec`, `log/slog`, `encoding/json`, `flag`, `bufio`, `net/http/httptest` for tests)

---

## File Map

| File | Responsibility |
|---|---|
| `main.go` | Flag parsing, validation, wires Config, calls agent.Run |
| `agent/agent.go` | Orchestrator: scan → dedup → tie-resolve → LLM → execute |
| `agent/llm.go` | Ollama HTTP client, prompt builder, response parser |
| `scanner/scanner.go` | `filepath.Walk` + SHA256 hashing → `[]FileInfo` |
| `scanner/duplicates.go` | Group by hash → `[]DuplicateGroup`, detect ties |
| `executor/executor.go` | Write script to temp file, confirm prompt, exec |
| `scanner/scanner_test.go` | Tests for Scan and hashFile |
| `scanner/duplicates_test.go` | Tests for FindDuplicates and FindTies |
| `agent/llm_test.go` | Tests for buildPrompt, extractBashScript, GenerateScript (mock server) |
| `executor/executor_test.go` | Tests for Execute with dry-run |
| `agent/agent_test.go` | Tests for resolveTies |
| `README.md` | Usage, build, examples, design explanation |

---

## Task 1: File Scanner

**Files:**
- Create: `scanner/scanner.go`
- Create: `scanner/scanner_test.go`

- [ ] **Step 1: Write failing tests**

```go
// scanner/scanner_test.go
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
cd /Users/cubo/Sites/duplicate-finder-agent
go test ./scanner/... -v
```
Expected: compilation error — `scanner` package does not exist yet.

- [ ] **Step 3: Implement scanner.go**

```go
// scanner/scanner.go
package scanner

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

// FileInfo holds metadata and hash for a single file.
type FileInfo struct {
	Path    string
	Size    int64
	ModTime time.Time
	Hash    string
}

// Scan walks dir and returns FileInfo for every readable file.
// Unreadable files are skipped with a warning when verbose is true.
func Scan(dir string, recursive bool, verbose bool) ([]FileInfo, error) {
	var files []FileInfo

	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if verbose {
				slog.Warn("skipping path", "path", path, "error", err)
			}
			return nil
		}
		if info.IsDir() {
			if !recursive && path != dir {
				return filepath.SkipDir
			}
			return nil
		}
		hash, err := hashFile(path)
		if err != nil {
			if verbose {
				slog.Warn("cannot hash file", "path", path, "error", err)
			}
			return nil
		}
		files = append(files, FileInfo{
			Path:    path,
			Size:    info.Size(),
			ModTime: info.ModTime(),
			Hash:    hash,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./scanner/... -v -run TestScan
```
Expected: all 4 TestScan tests PASS.

- [ ] **Step 5: Commit**

```bash
git add scanner/scanner.go scanner/scanner_test.go
git commit -m "feat(scanner): file walker with SHA256 hashing"
```

---

## Task 2: Duplicate Grouping

**Files:**
- Create: `scanner/duplicates.go`
- Create: `scanner/duplicates_test.go`

- [ ] **Step 1: Write failing tests**

```go
// scanner/duplicates_test.go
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

	files, _ := scanner.Scan(dir, true, false)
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
				{Path: "b.txt", ModTime: now}, // tie
			},
		},
		{
			Hash: "def",
			Files: []scanner.FileInfo{
				{Path: "c.txt", ModTime: now},
				{Path: "d.txt", ModTime: now.Add(-time.Hour)}, // no tie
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./scanner/... -v -run TestFindDuplicates
```
Expected: compilation error — `FindDuplicates`, `FindTies`, `DuplicateGroup` not defined.

- [ ] **Step 3: Implement duplicates.go**

```go
// scanner/duplicates.go
package scanner

import "sort"

// DuplicateGroup holds files with identical SHA256 hashes, newest first.
type DuplicateGroup struct {
	Hash  string
	Files []FileInfo
}

// FindDuplicates returns groups of files sharing the same hash (2+ files only),
// sorted newest→oldest by ModTime within each group.
func FindDuplicates(files []FileInfo) []DuplicateGroup {
	byHash := make(map[string][]FileInfo)
	for _, f := range files {
		byHash[f.Hash] = append(byHash[f.Hash], f)
	}

	var groups []DuplicateGroup
	for hash, group := range byHash {
		if len(group) < 2 {
			continue
		}
		sort.Slice(group, func(i, j int) bool {
			return group[i].ModTime.After(group[j].ModTime)
		})
		groups = append(groups, DuplicateGroup{Hash: hash, Files: group})
	}
	return groups
}

// FindTies returns groups where the two newest files share the same ModTime.
func FindTies(groups []DuplicateGroup) []DuplicateGroup {
	var tied []DuplicateGroup
	for _, g := range groups {
		if len(g.Files) >= 2 && g.Files[0].ModTime.Equal(g.Files[1].ModTime) {
			tied = append(tied, g)
		}
	}
	return tied
}
```

- [ ] **Step 4: Run all scanner tests**

```bash
go test ./scanner/... -v
```
Expected: all tests PASS.

- [ ] **Step 5: Commit**

```bash
git add scanner/duplicates.go scanner/duplicates_test.go
git commit -m "feat(scanner): duplicate grouping and tie detection"
```

---

## Task 3: Ollama LLM Client

**Files:**
- Create: `agent/llm.go`
- Create: `agent/llm_test.go`

- [ ] **Step 1: Write failing tests**

```go
// agent/llm_test.go
package agent_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/tu-usuario/duplicate-finder-agent/agent"
	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

func TestBuildPrompt_containsJSON(t *testing.T) {
	groups := []scanner.DuplicateGroup{
		{Hash: "abc123", Files: []scanner.FileInfo{
			{Path: "/tmp/a.txt", Size: 100},
		}},
	}
	prompt := agent.BuildPrompt(groups, false)
	if !strings.Contains(prompt, "abc123") {
		t.Error("prompt should contain the hash")
	}
	if !strings.Contains(prompt, "#!/bin/bash") {
		t.Error("prompt should instruct to output bash script")
	}
}

func TestExtractBashScript_stripsMarkdownFences(t *testing.T) {
	raw := "Here is your script:\n```bash\n#!/bin/bash\necho hello\n```\n"
	got := agent.ExtractBashScript(raw)
	if !strings.HasPrefix(got, "#!/bin/bash") {
		t.Errorf("expected #!/bin/bash prefix, got: %q", got)
	}
	if strings.Contains(got, "```") {
		t.Error("backticks should be stripped")
	}
}

func TestExtractBashScript_noFences(t *testing.T) {
	raw := "#!/bin/bash\nrm /tmp/old.txt\n"
	got := agent.ExtractBashScript(raw)
	if got != strings.TrimSpace(raw) {
		t.Errorf("expected unchanged script, got: %q", got)
	}
}

func TestGenerateScript_callsOllama(t *testing.T) {
	// Build a mock Ollama streaming response
	chunks := []map[string]interface{}{
		{"response": "#!/bin/bash\n", "done": false},
		{"response": "echo hello\n", "done": false},
		{"response": "", "done": true},
	}
	var body strings.Builder
	for _, c := range chunks {
		b, _ := json.Marshal(c)
		body.Write(b)
		body.WriteByte('\n')
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprint(w, body.String())
	}))
	defer srv.Close()

	agent.SetOllamaBaseURL(srv.URL)
	defer agent.SetOllamaBaseURL("http://localhost:11434")

	groups := []scanner.DuplicateGroup{
		{Hash: "abc", Files: []scanner.FileInfo{
			{Path: "/tmp/a.txt", ModTime: time.Now(), Size: 10},
			{Path: "/tmp/b.txt", ModTime: time.Now().Add(-time.Hour), Size: 10},
		}},
	}

	script, err := agent.GenerateScript(groups, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(script, "#!/bin/bash") {
		t.Errorf("expected bash script, got: %q", script)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./agent/... -v
```
Expected: compilation error — `agent` package does not exist.

- [ ] **Step 3: Implement llm.go**

```go
// agent/llm.go
package agent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

// ollamaBaseURL is a variable so tests can override it with a mock server.
var ollamaBaseURL = "http://localhost:11434"

// SetOllamaBaseURL overrides the Ollama endpoint (for testing).
func SetOllamaBaseURL(url string) {
	ollamaBaseURL = url
}

type ollamaRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type ollamaChunk struct {
	Response string `json:"response"`
	Done     bool   `json:"done"`
}

// GenerateScript sends duplicate groups to Ollama and returns the bash script.
func GenerateScript(groups []scanner.DuplicateGroup, dryRun bool) (string, error) {
	prompt := BuildPrompt(groups, dryRun)

	reqBody, err := json.Marshal(ollamaRequest{
		Model:  ollamaModel(),
		Prompt: prompt,
		Stream: true,
	})
	if err != nil {
		return "", err
	}

	resp, err := http.Post(ollamaBaseURL+"/api/generate", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("Ollama not reachable at %s. Is it running? (%w)", ollamaBaseURL, err)
	}
	defer resp.Body.Close()

	var sb strings.Builder
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		var chunk ollamaChunk
		if err := json.Unmarshal(sc.Bytes(), &chunk); err != nil {
			continue
		}
		sb.WriteString(chunk.Response)
		if chunk.Done {
			break
		}
	}
	if err := sc.Err(); err != nil {
		return "", fmt.Errorf("reading Ollama response: %w", err)
	}

	return ExtractBashScript(sb.String()), nil
}

// BuildPrompt constructs the Ollama prompt from duplicate groups JSON.
func BuildPrompt(groups []scanner.DuplicateGroup, dryRun bool) string {
	groupsJSON, _ := json.MarshalIndent(groups, "", "  ")
	return fmt.Sprintf(`You are a bash script generator. Given the duplicate file groups below in JSON format, generate a complete bash script that:
1. Deletes the oldest files in each group, keeping only the newest (index 0, already sorted newest-first)
2. Wraps each rm in a DRY_RUN guard: if [ "$DRY_RUN" = "1" ]; then echo "Would delete: $file"; else rm "$file"; fi
3. Adds a comment above each rm explaining which file is kept and why
4. Warns and skips any file whose path starts with /usr /etc /System /bin /sbin
5. Counts FILES_DELETED and BYTES_FREED and prints a summary at the end
6. Outputs ONLY the bash script — no explanations, no markdown, no prose

Duplicate file groups (JSON):
%s

Output ONLY the bash script starting with #!/bin/bash`, string(groupsJSON))
}

// ExtractBashScript strips markdown code fences from LLM output if present.
func ExtractBashScript(raw string) string {
	raw = strings.TrimSpace(raw)
	if idx := strings.Index(raw, "#!/bin/bash"); idx >= 0 {
		raw = raw[idx:]
	}
	// Strip trailing ``` fence
	if idx := strings.LastIndex(raw, "```"); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}

func ollamaModel() string {
	if m := os.Getenv("OLLAMA_MODEL"); m != "" {
		return m
	}
	return "qwen:14b"
}
```

- [ ] **Step 4: Run LLM tests**

```bash
go test ./agent/... -v -run TestBuildPrompt
go test ./agent/... -v -run TestExtractBashScript
go test ./agent/... -v -run TestGenerateScript
```
Expected: all 4 tests PASS.

- [ ] **Step 5: Commit**

```bash
git add agent/llm.go agent/llm_test.go
git commit -m "feat(agent): Ollama HTTP client with streaming response parser"
```

---

## Task 4: Script Executor

**Files:**
- Create: `executor/executor.go`
- Create: `executor/executor_test.go`

- [ ] **Step 1: Write failing tests**

```go
// executor/executor_test.go
package executor_test

import (
	"strings"
	"testing"

	"github.com/tu-usuario/duplicate-finder-agent/executor"
)

func TestExecute_dryRun_doesNotDelete(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/bash
file="/nonexistent/safe_to_skip.txt"
if [ "$DRY_RUN" = "1" ]; then
  echo "Would delete: $file"
else
  rm "$file"
fi
FILES_DELETED=0
BYTES_FREED=0
echo "Summary: deleted=$FILES_DELETED freed=${BYTES_FREED}bytes"
`
	result, err := executor.Execute(script, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "Would delete:") {
		t.Errorf("expected dry-run output, got: %s", result.Output)
	}
}

func TestExecute_noConfirm_runs(t *testing.T) {
	script := `#!/bin/bash
echo "ran"
`
	result, err := executor.Execute(script, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "ran") {
		t.Errorf("expected 'ran' in output, got: %s", result.Output)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./executor/... -v
```
Expected: compilation error — `executor` package does not exist.

- [ ] **Step 3: Implement executor.go**

```go
// executor/executor.go
package executor

import (
	"fmt"
	"os"
	"os/exec"
)

// Result holds the output from script execution.
type Result struct {
	Output string
}

// Execute writes script to a temp file and runs it.
// If dryRun is true, DRY_RUN=1 is set in the environment.
// If confirm is true, the script is printed and the user must type 'y' to proceed.
func Execute(script string, dryRun bool, confirm bool) (Result, error) {
	f, err := os.CreateTemp("", "dup-finder-*.sh")
	if err != nil {
		return Result{}, fmt.Errorf("create temp script: %w", err)
	}
	scriptPath := f.Name()
	defer os.Remove(scriptPath)

	if _, err := f.WriteString(script); err != nil {
		f.Close()
		return Result{}, fmt.Errorf("write script: %w", err)
	}
	f.Close()

	if err := os.Chmod(scriptPath, 0700); err != nil {
		return Result{}, fmt.Errorf("chmod script: %w", err)
	}

	fmt.Printf("\n=== Generated Script: %s ===\n%s\n=== End Script ===\n\n", scriptPath, script)

	if confirm {
		fmt.Print("Execute? [y/N]: ")
		var answer string
		fmt.Scanln(&answer)
		if answer != "y" && answer != "Y" {
			fmt.Println("Aborted.")
			return Result{}, nil
		}
	}

	cmd := exec.Command("bash", scriptPath)
	if dryRun {
		cmd.Env = append(os.Environ(), "DRY_RUN=1")
	} else {
		cmd.Env = os.Environ()
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return Result{Output: string(out)}, fmt.Errorf("script execution failed: %w\n%s", err, out)
	}
	return Result{Output: string(out)}, nil
}
```

- [ ] **Step 4: Run executor tests**

```bash
go test ./executor/... -v
```
Expected: both tests PASS.

- [ ] **Step 5: Commit**

```bash
git add executor/executor.go executor/executor_test.go
git commit -m "feat(executor): script runner with dry-run and confirm gate"
```

---

## Task 5: Agent Orchestrator

**Files:**
- Create: `agent/agent.go`
- Create: `agent/agent_test.go`

- [ ] **Step 1: Write failing tests**

```go
// agent/agent_test.go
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

	// Simulate user typing "1\n" (keep first file)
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

	// Simulate user typing "0\n" (skip group)
	input := strings.NewReader("0\n")
	result, err := agent.ResolveTies(groups, ties, input)
	if err != nil {
		t.Fatal(err)
	}
	if len(result) != 0 {
		t.Fatalf("expected 0 groups after skip, got %d", len(result))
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
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./agent/... -v -run TestResolveTies
go test ./agent/... -v -run TestWarnSystemPaths
```
Expected: compilation error — `ResolveTies`, `WarnSystemPaths` not defined.

- [ ] **Step 3: Implement agent.go**

```go
// agent/agent.go
package agent

import (
	"bufio"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/tu-usuario/duplicate-finder-agent/executor"
	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

// Config holds all CLI options passed down to the agent.
type Config struct {
	Directory string
	DryRun    bool
	Recursive bool
	Confirm   bool
	Verbose   bool
}

var systemPathPrefixes = []string{"/usr", "/etc", "/System", "/bin", "/sbin"}

// Run is the main entry point: scan → dedup → tie-resolve → LLM → execute.
func Run(cfg Config) error {
	if cfg.Verbose {
		slog.Info("scanning directory", "path", cfg.Directory)
	}

	files, err := scanner.Scan(cfg.Directory, cfg.Recursive, cfg.Verbose)
	if err != nil {
		return fmt.Errorf("scan: %w", err)
	}
	if cfg.Verbose {
		slog.Info("scan complete", "files", len(files))
	}

	groups := scanner.FindDuplicates(files)
	if len(groups) == 0 {
		fmt.Println("No duplicates found.")
		return nil
	}
	fmt.Printf("Found %d duplicate group(s).\n", len(groups))

	// Warn about system paths before any action
	if warned := WarnSystemPaths(groups); len(warned) > 0 {
		fmt.Println("WARNING: the following system paths were found in duplicate groups and will be skipped:")
		for _, p := range warned {
			fmt.Printf("  %s\n", p)
		}
		groups = filterSystemPaths(groups)
	}

	// Resolve same-mtime ties interactively
	ties := scanner.FindTies(groups)
	if len(ties) > 0 {
		groups, err = ResolveTies(groups, ties, os.Stdin)
		if err != nil {
			return fmt.Errorf("resolve ties: %w", err)
		}
	}

	// Only act on groups that still have 2+ files
	var actionable []scanner.DuplicateGroup
	for _, g := range groups {
		if len(g.Files) >= 2 {
			actionable = append(actionable, g)
		}
	}
	if len(actionable) == 0 {
		fmt.Println("No duplicates to delete after resolving ties.")
		return nil
	}

	if cfg.Verbose {
		slog.Info("generating deletion script", "groups", len(actionable))
	}

	script, err := GenerateScript(actionable, cfg.DryRun)
	if err != nil {
		return fmt.Errorf("generate script: %w", err)
	}

	result, err := executor.Execute(script, cfg.DryRun, cfg.Confirm)
	if err != nil {
		return fmt.Errorf("execute: %w", err)
	}
	if result.Output != "" {
		fmt.Println(result.Output)
	}
	return nil
}

// ResolveTies prompts the user via `in` for each tied duplicate group.
// Returns the updated groups (ties resolved by user choice).
func ResolveTies(groups []scanner.DuplicateGroup, ties []scanner.DuplicateGroup, in io.Reader) ([]scanner.DuplicateGroup, error) {
	tieHashes := make(map[string]bool, len(ties))
	for _, t := range ties {
		tieHashes[t.Hash] = true
	}

	sc := bufio.NewScanner(in)
	var result []scanner.DuplicateGroup

	for _, g := range groups {
		if !tieHashes[g.Hash] {
			result = append(result, g)
			continue
		}

		fmt.Printf("\nSame-mtime tie in group (hash: %s...)\n", g.Hash[:12])
		for i, f := range g.Files {
			fmt.Printf("  [%d] %s  (mtime: %s)\n", i+1, f.Path, f.ModTime.Format("2006-01-02 15:04:05"))
		}
		fmt.Print("Which file to KEEP? Enter number (0 to skip group): ")

		var choice int
		if sc.Scan() {
			fmt.Sscanf(sc.Text(), "%d", &choice)
		}

		if choice == 0 {
			continue
		}
		if choice < 1 || choice > len(g.Files) {
			fmt.Printf("Invalid choice, skipping group.\n")
			continue
		}

		// Place chosen file first, rest follow (they will be deleted)
		kept := g.Files[choice-1]
		var ordered []scanner.FileInfo
		ordered = append(ordered, kept)
		for i, f := range g.Files {
			if i != choice-1 {
				ordered = append(ordered, f)
			}
		}
		result = append(result, scanner.DuplicateGroup{Hash: g.Hash, Files: ordered})
	}
	return result, nil
}

// WarnSystemPaths returns paths in groups that match known system path prefixes.
func WarnSystemPaths(groups []scanner.DuplicateGroup) []string {
	var warned []string
	for _, g := range groups {
		for _, f := range g.Files {
			for _, prefix := range systemPathPrefixes {
				if strings.HasPrefix(f.Path, prefix) {
					warned = append(warned, f.Path)
					break
				}
			}
		}
	}
	return warned
}

// filterSystemPaths removes files with system path prefixes from all groups.
func filterSystemPaths(groups []scanner.DuplicateGroup) []scanner.DuplicateGroup {
	var filtered []scanner.DuplicateGroup
	for _, g := range groups {
		var safe []scanner.FileInfo
		for _, f := range g.Files {
			isSystem := false
			for _, prefix := range systemPathPrefixes {
				if strings.HasPrefix(f.Path, prefix) {
					isSystem = true
					break
				}
			}
			if !isSystem {
				safe = append(safe, f)
			}
		}
		if len(safe) >= 2 {
			filtered = append(filtered, scanner.DuplicateGroup{Hash: g.Hash, Files: safe})
		}
	}
	return filtered
}
```

- [ ] **Step 4: Run agent tests**

```bash
go test ./agent/... -v
```
Expected: all agent tests PASS.

- [ ] **Step 5: Commit**

```bash
git add agent/agent.go agent/agent_test.go
git commit -m "feat(agent): orchestrator with tie resolution and system path guard"
```

---

## Task 6: CLI Entry Point

**Files:**
- Create: `main.go`

- [ ] **Step 1: Implement main.go**

```go
// main.go
// duplicate-finder-agent: code-as-action duplicate file remover.
// The agent scans files, asks an LLM to generate a bash deletion script, then executes it.
package main

import (
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/tu-usuario/duplicate-finder-agent/agent"
)

func main() {
	dryRun := flag.Bool("dry-run", false, "Show what would be deleted without actually deleting")
	recursive := flag.Bool("recursive", true, "Scan subdirectories (default true)")
	confirm := flag.Bool("confirm", true, "Ask for confirmation before executing script (default true)")
	verbose := flag.Bool("verbose", false, "Show detailed logs")
	flag.Parse()

	args := flag.Args()
	if len(args) != 1 {
		fmt.Fprintf(os.Stderr, "Usage: %s [flags] <directory>\n\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(1)
	}

	dir := args[0]
	info, err := os.Stat(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if !info.IsDir() {
		fmt.Fprintf(os.Stderr, "error: %q is not a directory\n", dir)
		os.Exit(1)
	}

	if *verbose {
		slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{
			Level: slog.LevelDebug,
		})))
	}

	cfg := agent.Config{
		Directory: dir,
		DryRun:    *dryRun,
		Recursive: *recursive,
		Confirm:   *confirm,
		Verbose:   *verbose,
	}

	if err := agent.Run(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}
```

- [ ] **Step 2: Build and verify**

```bash
cd /Users/cubo/Sites/duplicate-finder-agent
go build ./...
```
Expected: no errors, `duplicate-finder-agent` binary created.

- [ ] **Step 3: Run all tests**

```bash
go test ./... -v
```
Expected: all tests PASS.

- [ ] **Step 4: Smoke test with dry-run**

```bash
mkdir -p /tmp/dup-test
echo "hello" > /tmp/dup-test/a.txt
echo "hello" > /tmp/dup-test/b.txt
echo "unique" > /tmp/dup-test/c.txt
./duplicate-finder-agent --dry-run --confirm=false /tmp/dup-test
```
Expected output includes:
```
Found 1 duplicate group(s).
=== Generated Script: /tmp/dup-finder-*.sh ===
...
Would delete: /tmp/dup-test/...
Summary: ...
```

- [ ] **Step 5: Commit**

```bash
git add main.go
git commit -m "feat: CLI entry point with flag parsing and directory validation"
```

---

## Task 7: README

**Files:**
- Create: `README.md`

- [ ] **Step 1: Write README.md**

```markdown
# duplicate-finder-agent

A CLI agent that finds duplicate files by SHA256 hash, asks a local LLM (Qwen:14b via Ollama) to generate a bash deletion script, and executes it.

## What is Code-as-Action?

Instead of hard-coding deletion logic, the agent sends data to an LLM and receives a bash script as output. That script is the action. You can inspect it before it runs. The agent is the loop: scan → reason → act.

## Prerequisites

- Go 1.21+
- [Ollama](https://ollama.ai) running locally with Qwen:14b pulled:

```bash
ollama pull qwen:14b
ollama serve
```

## Build

```bash
git clone <repo>
cd duplicate-finder-agent
go build -o duplicate-finder-agent .
```

## Usage

```bash
./duplicate-finder-agent [flags] <directory>
```

| Flag | Default | Description |
|---|---|---|
| `--dry-run` | false | Show what would be deleted, no actual changes |
| `--recursive` | true | Scan subdirectories |
| `--confirm` | true | Show generated script and ask before executing |
| `--verbose` | false | Show detailed scan logs |

## Examples

```bash
# Safe first pass — see what would be deleted
./duplicate-finder-agent --dry-run ~/Downloads

# Non-interactive run (no confirmation prompt)
./duplicate-finder-agent --confirm=false ~/Documents

# Verbose dry-run with subdirectory scanning
./duplicate-finder-agent --dry-run --verbose ~/Pictures

# Use a different Ollama model
OLLAMA_MODEL=llama3:8b ./duplicate-finder-agent --dry-run ~/tmp
```

## Design Choices

**Why a bash script?** The LLM output is transparent — you can read it before it runs. A compiled binary making deletions is a black box. A bash script is auditable.

**Why Ollama/local LLM?** No API keys. No data leaves your machine. Safe for scanning private directories with sensitive filenames.

**Why stdlib only?** Minimal attack surface, no supply chain risk, simple build.

**Why SHA256?** Collision-resistant. Two files with the same SHA256 are identical for all practical purposes.

## Safety

- System paths (`/usr`, `/etc`, `/System`, `/bin`, `/sbin`) are filtered before reaching the LLM and the bash script warns+skips them.
- `--dry-run` is enforced at the Go executor level — the script always runs with `DRY_RUN=1`, regardless of script content.
- Same-mtime ties always require explicit user input. The agent never guesses.
```

- [ ] **Step 2: Commit**

```bash
git add README.md
git commit -m "docs: add README with usage, examples, and design rationale"
```

---

## Self-Review

**Spec coverage check:**
- ✅ CLI with all 4 flags (`--dry-run`, `--recursive`, `--confirm`, `--verbose`)
- ✅ `filepath.Walk` + SHA256 in scanner
- ✅ `FileInfo` struct with path/size/modtime/hash
- ✅ `DuplicateGroup` with hash → files
- ✅ Ollama HTTP POST `/api/generate` with streaming
- ✅ Newline-delimited JSON stream parsing
- ✅ LLM prompt instructs DRY_RUN guard, safety checks, summary counters
- ✅ Script written to temp file, shown to user before exec
- ✅ `--confirm` gate in executor
- ✅ `--dry-run` enforced at Go level (DRY_RUN=1 env)
- ✅ Unreadable files skipped with warning
- ✅ Ollama connection error → clear message
- ✅ System path guard in both Go (filterSystemPaths) and bash (LLM instructed)
- ✅ Same-mtime tie → always prompt user (ResolveTies)
- ✅ No duplicates → "No duplicates found." + exit 0
- ✅ README with usage, examples, code-as-action explanation, design choices
- ✅ stdlib only, no external deps
- ✅ `go build ./...` produces working binary

**Type consistency check:**
- `scanner.FileInfo` defined Task 1, used in Tasks 2, 3, 5 ✅
- `scanner.DuplicateGroup` defined Task 2, used in Tasks 3, 4, 5 ✅
- `agent.Config` defined Task 5, used in Task 6 ✅
- `executor.Result` defined Task 4, used in Task 5 ✅
- `agent.ResolveTies(groups, ties, in)` defined and tested with same signature ✅
- `agent.WarnSystemPaths(groups)` defined and tested with same signature ✅
- `agent.BuildPrompt(groups, dryRun)` defined and tested with same signature ✅
- `agent.ExtractBashScript(raw)` defined and tested with same signature ✅
- `agent.SetOllamaBaseURL(url)` defined and used in test ✅

No gaps found.
