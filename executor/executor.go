package executor

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
)

// ErrAborted is returned when the user declines execution at the confirm prompt.
var ErrAborted = errors.New("execution aborted by user")

// Result holds the output from script execution.
type Result struct {
	Output string
}

// Execute writes script to a temp file and runs it.
// If dryRun is true, DRY_RUN=1 is set in the environment.
// If confirm is true, the script is printed and the user must type 'y' to proceed.
// in is used as the input reader for the confirmation prompt; pass nil when confirm=false.
func Execute(script string, dryRun bool, confirm bool, in io.Reader) (Result, error) {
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
		sc := bufio.NewScanner(in)
		var answer string
		if sc.Scan() {
			answer = sc.Text()
		}
		if answer != "y" && answer != "Y" {
			fmt.Println("Aborted.")
			return Result{}, ErrAborted
		}
	}

	cmd := exec.Command("bash", scriptPath)
	if dryRun {
		cmd.Env = append(os.Environ(), "DRY_RUN=1")
	}

	out, err := cmd.CombinedOutput()
	if err != nil {
		return Result{Output: string(out)}, fmt.Errorf("script execution failed: %w", err)
	}
	return Result{Output: string(out)}, nil
}
