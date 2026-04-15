package agent

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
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
	In        io.Reader // stdin for interactive prompts; defaults to os.Stdin if nil
}

var systemPathPrefixes = []string{"/usr", "/etc", "/System", "/bin", "/sbin"}

// Run is the main entry point: scan → dedup → tie-resolve → LLM → execute.
func Run(cfg Config) error {
	in := cfg.In
	if in == nil {
		in = os.Stdin
	}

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

	if warned := WarnSystemPaths(groups); len(warned) > 0 {
		fmt.Println("WARNING: the following system paths were found in duplicate groups and will be skipped:")
		for _, p := range warned {
			fmt.Printf("  %s\n", p)
		}
		groups = filterSystemPaths(groups)
	}

	ties := scanner.FindTies(groups)
	if len(ties) > 0 {
		groups, err = ResolveTies(groups, ties, in)
		if err != nil {
			return fmt.Errorf("resolve ties: %w", err)
		}
	}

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

	result, err := executor.Execute(script, cfg.DryRun, cfg.Confirm, in)
	if err != nil {
		if errors.Is(err, executor.ErrAborted) {
			fmt.Println("Aborted.")
			return nil
		}
		return fmt.Errorf("execute: %w", err)
	}
	if result.Output != "" {
		fmt.Println(result.Output)
	}
	return nil
}

// ResolveTies prompts the user via `in` for each tied duplicate group.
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

		hashPreview := g.Hash
		if len(hashPreview) > 12 {
			hashPreview = hashPreview[:12]
		}
		fmt.Printf("\nSame-mtime tie in group (hash: %s...)\n", hashPreview)
		for i, f := range g.Files {
			fmt.Printf("  [%d] %s  (mtime: %s)\n", i+1, f.Path, f.ModTime.Format("2006-01-02 15:04:05"))
		}
		fmt.Print("Which file to KEEP? Enter number (0 to skip group): ")

		var choice int
		for {
			if sc.Scan() {
				fmt.Sscanf(sc.Text(), "%d", &choice)
			}
			if choice == 0 || (choice >= 1 && choice <= len(g.Files)) {
				break
			}
			fmt.Printf("Invalid choice, enter 1-%d or 0 to skip: ", len(g.Files))
			choice = 0 // reset before next scan
		}

		if choice == 0 {
			continue
		}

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
			clean := filepath.Clean(f.Path)
			for _, prefix := range systemPathPrefixes {
				if strings.HasPrefix(clean, prefix) {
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
			clean := filepath.Clean(f.Path)
			isSystem := false
			for _, prefix := range systemPathPrefixes {
				if strings.HasPrefix(clean, prefix) {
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
