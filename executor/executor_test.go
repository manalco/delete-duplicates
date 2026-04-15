package executor_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tu-usuario/duplicate-finder-agent/executor"
)

func TestExecute_dryRun_doesNotDelete(t *testing.T) {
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
	result, err := executor.Execute(script, true, false, nil)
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
	result, err := executor.Execute(script, false, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "ran") {
		t.Errorf("expected 'ran' in output, got: %s", result.Output)
	}
}

func TestExecute_confirmYes_runs(t *testing.T) {
	script := "#!/bin/bash\necho confirmed\n"
	result, err := executor.Execute(script, false, true, strings.NewReader("y\n"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "confirmed") {
		t.Errorf("expected 'confirmed' in output, got: %s", result.Output)
	}
}

func TestExecute_confirmNo_aborts(t *testing.T) {
	script := "#!/bin/bash\necho should_not_run\n"
	_, err := executor.Execute(script, false, true, strings.NewReader("n\n"))
	if !errors.Is(err, executor.ErrAborted) {
		t.Errorf("expected ErrAborted, got: %v", err)
	}
}
