You are an expert Go developer. Create a complete, production-ready duplicate file finder agent in Go that uses the code-as-action paradigm.

## Core Requirements
- **Language**: Go 1.21+
- **Paradigm**: Code-as-action (agent generates and executes shell scripts as actions)
- **Local LLM**: Ollama with Qwen:14b (localhost:11434)
- **Interface**: CLI
- **Functionality**: Find duplicate files by SHA256 hash, delete oldest versions, keep newest

## Agent Workflow
1. Accept directory path as CLI argument
2. Recursively scan all files in the directory
3. Calculate SHA256 hash for each file
4. Group files by hash (identify duplicates)
5. Use Qwen (via Ollama) to generate a shell script that:
   - Lists duplicate groups with paths and modification dates
   - Generates `rm` commands to delete older files (keep newest by mtime)
   - Includes safety checks (confirmation prompts, dry-run option)
6. Execute the generated script
7. Report results (files deleted, space freed)

## Code Structure
duplicate-finder-agent/
├── main.go                    # CLI entry point
├── agent/
│   ├── agent.go             # Agent orchestration
│   └── llm.go               # Ollama integration (HTTP client to localhost:11434)
├── scanner/
│   ├── scanner.go           # File scanning & SHA256 hashing
│   └── duplicates.go        # Duplicate grouping logic
├── executor/
│   └── executor.go          # Script generation & execution (shell scripts)
├── go.mod
└── README.md

## Implementation Details

### CLI Interface
- Command: `./duplicate-finder-agent [flags] <directory>`
- Flags:
  - `--dry-run` (bool): Show what would be deleted without actually deleting
  - `--recursive` (bool): Scan subdirectories (default: true)
  - `--confirm` (bool): Ask for confirmation before execution (default: true)
  - `--verbose` (bool): Show detailed logs

### File Scanner
- Use `filepath.Walk()` to recursively scan files
- Calculate SHA256 for each file using `crypto/sha256`
- Store results in a map: `map[string][]FileInfo` (hash -> files)
- FileInfo struct: path, size, modtime, hash

### Ollama Integration
- HTTP POST to `http://localhost:11434/api/generate`
- Prompt template: "Given these duplicate files [JSON list], generate a bash script that deletes the oldest files in each group, keeping only the newest. Include comments and safety checks."
- Parse streaming response (Ollama returns newline-delimited JSON)

### Script Generation
- Agent generates bash script with:
  - Comments explaining each rm command
  - Confirmation prompt (if --confirm flag set)
  - Dry-run output (if --dry-run flag set)
  - File count and space savings summary
- Script is written to temp file and executed with `os/exec`

### Error Handling
- Handle file access errors gracefully (skip unreadable files, log warnings)
- Validate directory path exists
- Handle Ollama connection failures with clear error message
- Prevent accidental deletion of system files (warn if /usr, /etc, /System, etc.)

## Code Quality
- Use structured logging (fmt or log/slog)
- Add comments explaining code-as-action paradigm
- Include example usage in README
- Add error handling for all I/O operations
- Validate inputs (directory exists, is accessible)

## Deliverables
1. Complete, working Go project with all files above
2. Executable that can be built with `go build`
3. README.md with:
   - What the agent does
   - How to build/run
   - Example usage (with --dry-run, --confirm, --verbose)
   - Explanation of code-as-action paradigm
   - Design choices (why scripts, why Ollama, etc.)

## Important Notes
- Ensure Ollama is running on localhost:11434 before executing agent
- The agent should handle large directories efficiently
- Test with sample duplicate files
- Make sure all generated scripts are safe and include warnings