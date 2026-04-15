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
	prompt, err := agent.BuildPrompt(groups, false)
	if err != nil {
		t.Fatal(err)
	}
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
