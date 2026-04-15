package agent

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/tu-usuario/duplicate-finder-agent/scanner"
)

// ollamaBaseURL is a variable so tests can override it with a mock server.
var ollamaBaseURL = "http://localhost:11434"

var httpClient = &http.Client{Timeout: 5 * time.Minute}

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
	prompt, err := BuildPrompt(groups, dryRun)
	if err != nil {
		return "", err
	}

	reqBody, err := json.Marshal(ollamaRequest{
		Model:  ollamaModel(),
		Prompt: prompt,
		Stream: true,
	})
	if err != nil {
		return "", err
	}

	resp, err := httpClient.Post(ollamaBaseURL+"/api/generate", "application/json", bytes.NewReader(reqBody))
	if err != nil {
		return "", fmt.Errorf("Ollama not reachable at %s. Is it running? (%w)", ollamaBaseURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Ollama returned HTTP %d", resp.StatusCode)
	}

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
func BuildPrompt(groups []scanner.DuplicateGroup, dryRun bool) (string, error) {
	groupsJSON, err := json.MarshalIndent(groups, "", "  ")
	if err != nil {
		return "", fmt.Errorf("marshal groups: %w", err)
	}
	return fmt.Sprintf(`You are a bash script generator. Given the duplicate file groups below in JSON format, generate a complete bash script that:
1. Deletes the oldest files in each group, keeping only the newest (index 0, already sorted newest-first)
2. Wraps each rm in a DRY_RUN guard: if [ "$DRY_RUN" = "1" ]; then echo "Would delete: $file"; else rm "$file"; fi
3. Adds a comment above each rm explaining which file is kept and why
4. Warns and skips any file whose path starts with /usr /etc /System /bin /sbin
5. Counts FILES_DELETED and BYTES_FREED and prints a summary at the end
6. Outputs ONLY the bash script — no explanations, no markdown, no prose

Duplicate file groups (JSON):
%s

Output ONLY the bash script starting with #!/bin/bash`, string(groupsJSON)), nil
}

// ExtractBashScript strips markdown code fences from LLM output if present.
func ExtractBashScript(raw string) string {
	raw = strings.TrimSpace(raw)
	start := strings.Index(raw, "#!/bin/bash")
	if start < 0 {
		return raw
	}
	raw = raw[start:]
	// Find the closing fence that follows the script start (not a fence before it)
	if idx := strings.Index(raw, "\n```"); idx >= 0 {
		raw = raw[:idx]
	}
	return strings.TrimSpace(raw)
}

func ollamaModel() string {
	if m := os.Getenv("OLLAMA_MODEL"); m != "" {
		return m
	}
	return "llama3:8b"
}
