package agents_test

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/golbinski/kalka/internal/agents"
	"github.com/golbinski/kalka/internal/agents/agentstest"
	"github.com/golbinski/kalka/skills"
)

var claude, copilot = agents.Tools[0], agents.Tools[1]

// tree is every file under dir with its text.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(raw)
		return err
	})
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	return out
}

func names(files map[string]string) string {
	var out []string
	for p := range files {
		out = append(out, p)
	}
	slices.Sort(out)
	return strings.Join(out, " ")
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

const (
	whole = ".claude-plugin/marketplace.json plugins/kalka/.claude-plugin/plugin.json plugins/kalka/.plugin/plugin.json " +
		"plugins/kalka/skills/kalka-review/SKILL.md plugins/kalka/skills/kalka-walkthrough/SKILL.md plugins/kalka/skills/kalka/SKILL.md"
	withHooks = ".claude-plugin/marketplace.json plugins/kalka/.claude-plugin/plugin.json plugins/kalka/.plugin/plugin.json " +
		"plugins/kalka/hooks/copilot.json plugins/kalka/hooks/hooks.json " +
		"plugins/kalka/skills/kalka-review/SKILL.md plugins/kalka/skills/kalka-walkthrough/SKILL.md plugins/kalka/skills/kalka/SKILL.md"
)

// kalka: kalka.agents#asked-first, kalka.agents#own-commands
func TestConnectAndDisconnect(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "kalka")
	a, f := agentstest.New(dir, "1.0.0", "claude", "copilot", "kalka")

	// Before anything is connected nothing is written and no tool runs.
	if s := a.State(); s.Any() || s.Written != "" || s.Tools[0].State != agents.NotConnected || s.Problem != "" {
		t.Errorf("before: %+v", s)
	}
	must(t, a.Refresh())
	if err := a.SetChecks(true); !errors.Is(err, agents.ErrNotConnected) {
		t.Errorf("a setting without a folder: %v", err)
	}
	if _, err := os.Stat(dir); err == nil || len(f.Ran) > 0 {
		t.Fatalf("something was written or run: %v", f.Ran)
	}

	for range 2 {
		must(t, a.Connect(claude))
	}
	if got := tree(t, a.Dir()); names(got) != whole || got["plugins/kalka/skills/kalka/SKILL.md"] != string(skills.Guide()) {
		t.Errorf("folder: %s", names(got))
	}
	s := a.State()
	if s.Tools[0].State != agents.Connected || s.Tools[1].State != agents.NotConnected || s.Written != "1.0.0" || s.Checks || s.Problem != "" {
		t.Errorf("connected: %+v", s)
	}

	must(t, a.Connect(copilot))
	must(t, a.Connect(copilot)) // it refuses a folder it has
	if s := a.State(); s.Tools[1].State != agents.Connected || s.Tools[1].Problem != "" {
		t.Errorf("Copilot: %+v", s.Tools[1])
	}
	must(t, a.Disconnect(claude))
	if names(tree(t, a.Dir())) != whole {
		t.Error("the folder went while Copilot uses it")
	}
	must(t, a.Disconnect(copilot))
	must(t, a.Disconnect(copilot))
	if len(tree(t, a.Dir())) > 0 || len(f.Market) > 0 || f.Installed["claude"] || f.Installed["copilot"] {
		t.Errorf("left behind: %v %+v", tree(t, a.Dir()), f)
	}
	if a.State().Any() {
		t.Error("still connected")
	}
}

func TestManifests(t *testing.T) {
	a, _ := agentstest.New(t.TempDir(), "1.2.3", "claude")
	must(t, a.Connect(claude))
	must(t, a.SetChecks(true))
	files := tree(t, a.Dir())
	if names(files) != withHooks {
		t.Fatalf("with checks: %s", names(files))
	}
	for path, want := range map[string]map[string]string{
		"plugins/kalka/.claude-plugin/plugin.json": {"name": "kalka", "version": "1.2.3", "hooks": ""},
		"plugins/kalka/.plugin/plugin.json":        {"name": "kalka", "version": "1.2.3", "hooks": "hooks/copilot.json"},
	} {
		var m map[string]any
		must(t, json.Unmarshal([]byte(files[path]), &m))
		for k, v := range want {
			if got, _ := m[k].(string); got != v {
				t.Errorf("%s: %s is %q", path, k, got)
			}
		}
	}
	for path, parts := range map[string][]string{
		"plugins/kalka/hooks/hooks.json":   {`"PostToolUse"`, `"matcher": "Edit|Write"`, `"if": "Edit(*.md)"`, `"if": "Write(*.md)"`, `"command": "kalka check --hook"`, `"timeout": 10`},
		"plugins/kalka/hooks/copilot.json": {`"version": 1`, `"postToolUse"`, `"matcher": "create|edit|apply_patch"`, `"command": "kalka check --hook"`, `"timeoutSec": 10`},
	} {
		for _, p := range parts {
			if !strings.Contains(files[path], p) {
				t.Errorf("%s lacks %s:\n%s", path, p, files[path])
			}
		}
	}
	must(t, a.SetChecks(false))
	if got := tree(t, a.Dir()); names(got) != whole || strings.Contains(got["plugins/kalka/.plugin/plugin.json"], "hooks") {
		t.Errorf("without checks: %s", names(got))
	}
}

// kalka: kalka.agents#newer-stays
func TestRefresh(t *testing.T) {
	dir := t.TempDir()
	old, f := agentstest.New(dir, "1.0.0", "claude")
	must(t, old.Connect(claude))
	must(t, old.SetChecks(true))
	stale := filepath.Join(old.Dir(), "plugins", "kalka", "skills", "gone", "SKILL.md")
	must(t, os.MkdirAll(filepath.Dir(stale), 0o755))
	must(t, os.WriteFile(stale, []byte("x"), 0o644))
	before := tree(t, old.Dir())

	// An older kalka, the same one and a build of one's own leave it.
	for _, v := range []string{"0.9.0", "1.0.0", "1.0.0-rc1", "dev"} {
		must(t, f.Agents(dir, v).Refresh())
		if names(tree(t, old.Dir())) != names(before) {
			t.Errorf("%s changed the folder", v)
		}
	}
	// A newer one writes it, keeps the setting, and removes what it does
	// not have. Several at once leave a whole folder.
	var wg sync.WaitGroup
	for _, v := range []string{"1.1.0", "1.2.0", "1.1.0", "1.2.0"} {
		wg.Go(func() {
			if err := f.Agents(dir, v).Refresh(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	must(t, f.Agents(dir, "1.2.0").Refresh())
	got := tree(t, old.Dir())
	if names(got) != withHooks {
		t.Errorf("after: %s", names(got))
	}
	for _, m := range []string{".claude-plugin", ".plugin"} {
		if !strings.Contains(got["plugins/kalka/"+m+"/plugin.json"], `"version": "1.2.0"`) {
			t.Errorf("%s: %s", m, got["plugins/kalka/"+m+"/plugin.json"])
		}
	}
	if !slices.Equal(f.Ran, []string{"claude plugin list --json", "claude plugin marketplace list --json", "claude plugin marketplace add " + old.Dir(), "claude plugin install kalka@kalka"}) {
		t.Errorf("a refresh ran %v", f.Ran)
	}
	// Connecting writes it whatever the version.
	must(t, f.Agents(dir, "dev").Connect(claude))
	if s := f.Agents(dir, "dev").State(); s.Written != "dev" || !s.Checks {
		t.Errorf("connect with dev: %+v", s)
	}
}

func TestToolThatIsNotThere(t *testing.T) {
	a, f := agentstest.New(t.TempDir(), "1.0.0", "claude")
	err := a.Connect(copilot)
	if err == nil || !strings.Contains(err.Error(), "Copilot CLI was not found") || !strings.Contains(err.Error(), "copilot plugin marketplace add ") || !strings.Contains(err.Error(), "copilot plugin install kalka@kalka") {
		t.Errorf("%v", err)
	}
	if a.State().Tools[1].State != agents.NotFound {
		t.Error("it is found")
	}
	// A tool that was connected and cannot be found may still use the folder.
	f.Here = []string{"claude", "copilot"}
	must(t, a.Connect(copilot))
	must(t, a.Connect(claude))
	f.Here = []string{"claude"}
	must(t, a.Disconnect(claude))
	if names(tree(t, a.Dir())) != whole {
		t.Error("the folder went")
	}
	if err := a.Disconnect(copilot); err == nil || !strings.Contains(err.Error(), "copilot plugin marketplace remove kalka --force") {
		t.Errorf("%v", err)
	}
}

func TestToolThatFails(t *testing.T) {
	a, f := agentstest.New(t.TempDir(), "1.0.0", "claude", "kalka")
	f.Fail["claude plugin install"] = "plugins are turned off here"
	err := a.Connect(claude)
	var e *agents.Error
	if !errors.As(err, &e) || !strings.Contains(e.Message, "plugins are turned off here") || len(e.ByHand) != 2 {
		t.Errorf("%v", err)
	}
	if len(tree(t, a.Dir())) == 0 {
		t.Error("the commands to run by hand need the folder")
	}
	delete(f.Fail, "claude plugin install")
	must(t, a.Connect(claude))
	f.Fail["claude plugin list"] = "an answer of its own"
	if s := a.State().Tools[0]; s.State != agents.Unknown || s.Problem != "an answer of its own" {
		t.Errorf("%+v", s)
	}
	if err := a.Disconnect(claude); err == nil || len(tree(t, a.Dir())) == 0 {
		t.Errorf("disconnected without an answer: %v", err)
	}
}

// A marketplace kalka of another folder is none of this kalka's.
func TestAnotherFolder(t *testing.T) {
	a, f := agentstest.New(t.TempDir(), "1.0.0", "claude", "copilot")
	other := f.Agents(t.TempDir(), "1.0.0")
	must(t, other.Connect(claude))
	must(t, a.Connect(copilot))
	if s := a.State(); s.Tools[0].State != agents.NotConnected {
		t.Errorf("%+v", s.Tools[0])
	}
	must(t, a.Disconnect(claude))
	if !other.State().Any() {
		t.Error("it took the other folder out")
	}
}

func TestProblems(t *testing.T) {
	dir := t.TempDir()
	a, f := agentstest.New(dir, "1.0.0", "claude")
	must(t, a.Connect(claude))
	if s := a.State(); !strings.Contains(s.Problem, "PATH") || s.Fix == "" {
		t.Errorf("no kalka on the PATH: %+v", s)
	}
	f.Here = append(f.Here, "kalka")
	must(t, os.RemoveAll(a.Dir()))
	if s := a.State(); !strings.Contains(s.Problem, "missing") || !strings.Contains(s.Fix, "kalka agents connect claude") {
		t.Errorf("no folder: %+v", s)
	}
	must(t, a.Connect(claude))
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		return // the folder cannot be made read-only
	}
	locked := filepath.Join(a.Dir(), "plugins", "kalka", ".plugin")
	must(t, os.Chmod(locked, 0o500))
	defer os.Chmod(locked, 0o700)
	newer := f.Agents(dir, "1.1.0")
	if err := newer.Refresh(); err == nil {
		t.Error("a folder that cannot be written")
	}
	if s := newer.State(); !strings.Contains(s.Problem, "is of kalka 1.0.0, and this is 1.1.0: ") {
		t.Errorf("behind: %+v", s)
	}
}
