// Package hooks tests the Claude Code hook scripts in this directory by
// running them the way Claude Code does: JSON on stdin, exit code and
// stderr as the result.
package hooks

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/meluhhan/clauker/tracker/internal/pipeline"
	"github.com/meluhhan/clauker/tracker/internal/receiver"
	"github.com/meluhhan/clauker/tracker/internal/store"
)

const script = "secret-guard.sh"

// rep returns s repeated n times. Fake keys are built at run time, so no
// file in the repository looks like a real key to secret scanners.
func rep(s string, n int) string { return strings.Repeat(s, n) }

// hookInput returns the JSON Claude Code sends to a UserPromptSubmit hook.
func hookInput(t *testing.T, prompt string) string {
	t.Helper()
	b, err := json.Marshal(map[string]string{
		"session_id":      "2a7c1e0f-5b9d-4c3e-8f61-0d2b9e4a7c15",
		"transcript_path": "/tmp/t.jsonl",
		"cwd":             "/tmp",
		"hook_event_name": "UserPromptSubmit",
		"prompt":          prompt,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

type result struct {
	code           int
	stdout, stderr string
}

// runHook runs the script with input on stdin, HOME set to home and the
// telemetry endpoint set to endpoint.
func runHook(t *testing.T, input, home, endpoint string) result {
	t.Helper()
	cmd := exec.Command("sh", script)
	cmd.Stdin = strings.NewReader(input)
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + home, "OTEL_EXPORTER_OTLP_ENDPOINT=" + endpoint}
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return result{code, stdout.String(), stderr.String()}
}

func TestSecretGuardDecisions(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	// Port 9 (discard) has no listener, so alerts fail fast and the
	// decision alone is tested.
	const closed = "http://127.0.0.1:9"

	blocked := []struct{ name, secret, kind string }{
		{"anthropic", "sk-ant-api03-" + rep("a1B2", 10), "Anthropic"},
		{"anthropic admin", "sk-ant-admin01-" + rep("Zz9_", 6), "Anthropic"},
		{"openai project", "sk-proj-" + rep("q7W-", 8), "OpenAI"},
		{"openai legacy", "sk-" + rep("a", 20) + "T3BlbkFJ" + rep("b", 20), "OpenAI"},
		{"aws", "AKIA" + rep("Q7", 8), "AWS"},
		{"aws temporary", "ASIA" + rep("Z3", 8), "AWS"},
		{"github classic", "ghp_" + rep("x9", 18), "GitHub"},
		{"github fine-grained", "github_pat_" + rep("A1_", 10), "GitHub"},
		{"slack", "xoxb-" + rep("1234-", 4), "Slack"},
		{"google", "AIza" + rep("k", 35), "Google"},
		{"private key", "-----BEGIN RSA PRIVATE KEY-----\\nMIIE", "private key"},
		{"openssh key", "-----BEGIN OPENSSH PRIVATE KEY-----", "private key"},
	}
	for _, tc := range blocked {
		t.Run("blocks "+tc.name, func(t *testing.T) {
			r := runHook(t, hookInput(t, "please use "+tc.secret+" for the deploy"), t.TempDir(), closed)
			if r.code != 2 {
				t.Fatalf("exit = %d, want 2 (blocked); stderr %q", r.code, r.stderr)
			}
			if !strings.Contains(r.stderr, tc.kind) {
				t.Errorf("stderr %q does not name the key kind %q", r.stderr, tc.kind)
			}
			if strings.Contains(r.stderr, tc.secret) || strings.Contains(r.stdout, tc.secret) {
				t.Error("hook output repeats the secret")
			}
			if r.stdout != "" {
				t.Errorf("stdout = %q, want empty (it would be added to the prompt)", r.stdout)
			}
		})
	}

	allowed := []struct{ name, input string }{
		{"plain prompt", hookInput(t, "refactor the login handler and add tests")},
		{"talks about key prefixes", hookInput(t, "keys look like sk-ant-api03-... or AKIA...; how do I rotate them?")},
		{"aws documentation sample", hookInput(t, "the docs use AKIA"+"IOSFODNN7EXAMPLE as a sample")},
		{"short look-alikes", hookInput(t, "task-0123456789abcdef disk-ABCDEF ghp_short xoxb-1")},
		{"not json", "this is not json"},
		{"empty input", ""},
	}
	for _, tc := range allowed {
		t.Run("allows "+tc.name, func(t *testing.T) {
			r := runHook(t, tc.input, t.TempDir(), closed)
			if r.code != 0 || r.stdout != "" || r.stderr != "" {
				t.Fatalf("got exit %d, stdout %q, stderr %q; want a silent exit 0", r.code, r.stdout, r.stderr)
			}
		})
	}
}

// TestSecretGuardAlertsTheTracker runs the hook against a real tracker and
// checks the stored alert holds the kind and session but not the key.
func TestSecretGuardAlertsTheTracker(t *testing.T) {
	if _, err := exec.LookPath("curl"); err != nil {
		t.Skip("no curl")
	}
	const token = "hook-test-token"
	dataDir, home := t.TempDir(), t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, ".config", "claudetrack"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".config", "claudetrack", "token"), []byte(token+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := store.Open(dataDir, 0)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.DiscardHandler)
	srv := httptest.NewServer(receiver.NewHandler(pipeline.NewTracker(s, nil, logger), receiver.Config{
		Token: token, Logger: logger,
	}))
	defer srv.Close()

	secret := "AKIA" + rep("M4", 8)
	r := runHook(t, hookInput(t, "deploy with "+secret), home, srv.URL)
	if r.code != 2 {
		t.Fatalf("exit = %d, want 2; stderr %q", r.code, r.stderr)
	}

	day := time.Now().UTC().Format(time.DateOnly)
	raw, err := os.ReadFile(filepath.Join(dataDir, pipeline.AlertsTable, day+".ndjson"))
	if err != nil {
		t.Fatalf("no alert stored: %v", err)
	}
	var row map[string]any
	if err := json.Unmarshal(bytes.TrimSpace(raw), &row); err != nil {
		t.Fatalf("stored alert is not one JSON row: %v; %q", err, raw)
	}
	if row["kind"] != "aws" || row["session_id"] != "2a7c1e0f-5b9d-4c3e-8f61-0d2b9e4a7c15" {
		t.Errorf("alert = %v, want kind aws and the hook's session id", row)
	}
	if bytes.Contains(raw, []byte(secret)) || bytes.Contains(raw, []byte("deploy with")) {
		t.Error("stored alert contains the key or the prompt")
	}
}
