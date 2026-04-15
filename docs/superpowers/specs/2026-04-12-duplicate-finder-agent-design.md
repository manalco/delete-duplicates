# Duplicate Finder Agent — Design Spec

**Date:** 2026-04-12
**Status:** Approved

---

## Overview

CLI agent in Go that scans a directory for duplicate files (by SHA256 hash), uses a local Ollama LLM (Qwen:14b) to generate a bash script that deletes older duplicates, then executes it. Follows the code-as-action paradigm: the LLM's output is executable code, not just advice.

---

## Architecture

```
CLI (main.go)
    └─> agent.go (orchestrator)
            ├─> scanner.go     — filepath.Walk + SHA256 → []FileInfo
            ├─> duplicates.go  — group by hash → map[hash][]FileInfo
            ├─> llm.go         — POST /api/generate → streaming bash script
            └─> executor.go    — write to tmp file, show user, exec or dry-run
```

### File Structure

```
duplicate-finder-agent/
├── main.go
├── agent/
│   ├── agent.go
│   └── llm.go
├── scanner/
│   ├── scanner.go
│   └── duplicates.go
├── executor/
│   └── executor.go
├── go.mod
└── README.md
```

---

## CLI Interface

```
./duplicate-finder-agent [flags] <directory>

Flags:
  --dry-run    bool  Show what would be deleted, no actual deletion (default: false)
  --recursive  bool  Scan subdirectories (default: true)
  --confirm    bool  Ask for confirmation before executing script (default: true)
  --verbose    bool  Show detailed logs
```

---

## Data Flow

1. Parse CLI flags and validate directory path
2. Scan directory → `[]FileInfo` (path, size, modtime, SHA256 hash)
3. Group by hash → `[]DuplicateGroup` (only groups with 2+ files)
4. Detect same-mtime ties within groups → prompt user interactively to choose which file to keep
5. Serialize duplicate groups to JSON, send to Qwen via Ollama `/api/generate`
6. Receive streaming bash script response, collect full output
7. Write script to `/tmp/dup-finder-*.sh`
8. If `--confirm`: display script to user, prompt "Execute? [y/N]"
9. If `--dry-run`: execute script with `DRY_RUN=1` (script prints instead of deletes)
10. Execute script, capture output, print summary (files deleted, bytes freed)

---

## Data Structures

```go
// scanner/scanner.go
type FileInfo struct {
    Path    string
    Size    int64
    ModTime time.Time
    Hash    string
}

// scanner/duplicates.go
type DuplicateGroup struct {
    Hash  string
    Files []FileInfo // sorted newest→oldest by ModTime
}

// agent/agent.go
type Config struct {
    Directory string
    DryRun    bool
    Recursive bool
    Confirm   bool
    Verbose   bool
}
```

---

## LLM Integration

- Endpoint: `POST http://localhost:11434/api/generate`
- Model: `qwen:14b` (configurable via env `OLLAMA_MODEL`)
- Response: newline-delimited JSON stream, collect `response` fields until `done: true`
- Prompt template sends `[]DuplicateGroup` as JSON and instructs Qwen to generate bash that:
  - Checks `$DRY_RUN` env var at top — prints instead of deletes when set
  - Comments each `rm` command explaining which file is kept and why
  - Warns if any path starts with `/usr`, `/etc`, `/System`, `/bin`, `/sbin`
  - Tracks `FILES_DELETED` and `BYTES_FREED` counters, prints summary at end

---

## Error Handling & Safety

| Scenario | Behavior |
|---|---|
| Unreadable file | Log warning if `--verbose`, skip, continue |
| Ollama unreachable | Fail fast: `"Ollama not reachable at localhost:11434. Is it running?"` |
| Streaming parse error | Collect full response, retry once, then fail showing raw output |
| Script exec error | Print stderr, exit non-zero |
| System path in duplicate | Warn in Go before sending to LLM; bash script also warns (defense in depth) |
| Same-mtime tie | Always prompt user interactively — never delete without explicit choice |
| No duplicates found | Print `"No duplicates found."`, exit 0 |
| `--dry-run` | Enforced in Go executor — disk never touched regardless of script content |

---

## Dependencies

Stdlib only: `crypto/sha256`, `net/http`, `os/exec`, `encoding/json`, `log/slog`, `flag`, `filepath`

No external packages required.

---

## Design Decisions

**Why code-as-action?** The LLM output is a bash script — inspectable, auditable, executable. User can review before running. The "agent" is the loop: scan → reason → act.

**Why Ollama/Qwen local?** No API keys, no data leaves the machine. Safe for scanning private directories.

**Why bash script instead of Go deletion?** Bash is transparent — user sees exactly what will run. Easier to audit than compiled Go logic.

**Why stdlib only?** Minimal dependencies = easier build, no supply chain risk, matches production-readiness goal.
