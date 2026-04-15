# duplicate-finder-agent

A CLI agent that finds duplicate files by SHA256 hash, asks a local LLM (llama3:8b via Ollama) to generate a bash deletion script, and executes it.

## What is Code-as-Action?

Instead of hard-coding deletion logic, the agent sends data to an LLM and receives a bash script as output. That script is the action. You can inspect it before it runs. The agent is the loop: scan → reason → act.

## Prerequisites

- Go 1.21+
- [Ollama](https://ollama.ai) running locally with llama3:8b pulled:

```bash
ollama pull llama3:8b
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
OLLAMA_MODEL=qwen:14b ./duplicate-finder-agent --dry-run ~/tmp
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
