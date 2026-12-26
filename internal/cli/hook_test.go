package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func runHook(t *testing.T, in string) string {
	t.Helper()
	var out, errs bytes.Buffer
	if code := run([]string{"check", "--hook"}, strings.NewReader(in), &out, &errs, time.Now); code != exitOK || errs.Len() > 0 {
		t.Errorf("exit %d, %q", code, errs.String())
	}
	return out.String()
}

// kalka check --hook with the input of both tools (docs/agents.md).
//
// kalka: kalka.agents#hook-is-silent, kalka.agents#hook-tells-errors
func TestCheckHook(t *testing.T) {
	t.Setenv("KALKA_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	trace := "# Returns\n\n## Plan\n\n```trace\nlane code\n\nstep C1: Close the loan\n"
	for name, text := range map[string]string{
		"errors.md":   trace + "  ref gh:src/a.py#L1\n  ref gh:src/b.py#L1\n```\n",
		"clean.md":    trace + "```\n",
		"warnings.md": trace + "  x-note mine\n  because it is late\n```\n",
		"key.md":      "---\nkalka_id: no-uuid\n---\n\n# Returns\n",
		"other.md":    "# Notes\n\nA trace of the kalka_ keys.\n\n````markdown\n```trace\nstep: no\n```\n````\n",
		"errors.txt":  trace + "  ref gh:src/a.py#L1\n  ref gh:src/b.py#L1\n```\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	js := func(v any) string {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	input := map[string]func(path string) string{
		"claude": func(p string) string {
			return js(map[string]any{"hook_event_name": "PostToolUse", "cwd": dir, "tool_name": "Edit", "tool_input": map[string]any{"file_path": p, "old_string": "a", "new_string": "b"}})
		},
		"copilot": func(p string) string {
			return js(map[string]any{"cwd": dir, "toolName": "edit", "toolArgs": map[string]any{"path": p}})
		},
		"copilot, arguments as text": func(p string) string {
			return js(map[string]any{"cwd": dir, "toolName": "create", "toolArgs": js(map[string]any{"path": p})})
		},
	}
	for tool, in := range input {
		for name, want := range map[string]string{
			"errors.md": "keyword-repeated (SYNTAX11)", "key.md": "kalka-id-invalid (DOC05)",
			"clean.md": "", "warnings.md": "", "other.md": "", "errors.txt": "", "gone.md": "",
		} {
			for _, path := range []string{filepath.Join(dir, name), name} {
				out := runHook(t, in(path))
				if want == "" {
					if out != "" {
						t.Errorf("%s, %s: %s", tool, name, out)
					}
					continue
				}
				var got struct {
					Additional string `json:"additionalContext"`
					Hook       struct {
						Event      string `json:"hookEventName"`
						Additional string `json:"additionalContext"`
					} `json:"hookSpecificOutput"`
				}
				if err := json.Unmarshal([]byte(out), &got); err != nil {
					t.Fatalf("%s: %v\n%s", tool, err, out)
				}
				says, other := got.Additional, got.Hook.Additional
				if tool == "claude" {
					says, other = other, says
					if got.Hook.Event != "PostToolUse" {
						t.Errorf("event %q", got.Hook.Event)
					}
				}
				if !strings.Contains(says, want) || other != "" {
					t.Errorf("%s, %s: %s", tool, name, out)
				}
			}
		}
	}
	for _, in := range []string{"", "not JSON", "[]", "{}", `{"tool_input": 3}`, `{"tool_input": {"file_path": 3}}`, `{"toolArgs": "no"}`} {
		if out := runHook(t, in); out != "" {
			t.Errorf("%q: %s", in, out)
		}
	}
}

func TestKalkaFile(t *testing.T) {
	for text, want := range map[string]bool{
		"---\ntitle: x\nkalka_kind: domain\n---\n": true,
		"---\nkalka_kind: domain\n":                true, // never closed
		"---\ntitle: x\n---\nkalka_kind: domain\n": false,
		"~~~ goals v2\ngoal G1: x\n":               true,
		"```goals\r\ngoal G1: x\r\n```\r\n":        true,
		"```yaml\n```goals\n```\n":                 false,
		"```tracer\n```\n":                         false,
		"```walkthrough\nstop W1: A\n```\n":        true,
		"    ```trace\n":                           false,
	} {
		if got := kalkaFile([]byte(text)); got != want {
			t.Errorf("%q: %v", text, got)
		}
	}
}

// A patch of Copilot CLI names several files; those it leaves are checked.
func TestCheckHookPatch(t *testing.T) {
	t.Setenv("KALKA_CONFIG_DIR", t.TempDir())
	dir := t.TempDir()
	twice := "# Returns\n\n```goals\ngoal G1: a\ngoal G1: b\n```\n"
	for _, f := range []string{"new.md", "changed.md", "moved.md", "quoted.md"} {
		if err := os.WriteFile(filepath.Join(dir, f), []byte(twice), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, nl := range []string{"\n", "\r\n"} {
		patch := strings.Join([]string{"*** Begin Patch", "*** Add File: " + filepath.Join(dir, "new.md"), "+# Returns", "+*** Add File: quoted.md",
			"*** Update File: changed.md", "@@", "-a", "+b", "*** Update File: before.md", "*** Move to: moved.md", "*** Delete File: gone.md", "*** End Patch"}, nl)
		in, _ := json.Marshal(map[string]any{"cwd": dir, "toolName": "apply_patch", "toolArgs": patch})
		var got struct{ AdditionalContext string }
		if err := json.Unmarshal([]byte(runHook(t, string(in))), &got); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"new.md", "changed.md", "moved.md"} {
			if strings.Count(got.AdditionalContext, filepath.Join(dir, f)+":5: ") != 1 {
				t.Errorf("%s: %s", f, got.AdditionalContext)
			}
		}
		if strings.Contains(got.AdditionalContext, "quoted.md") {
			t.Errorf("a file the patch only quotes: %s", got.AdditionalContext)
		}
	}
}
