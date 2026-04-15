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
