package cli

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const (
	projRoot  = "---\nkalka_kind: domain\nkalka_domain: library\n---\n# Library\n\n```invariants\ninvariant L1: A copy is lent to one member\n```\n"
	projLoans = "---\nkalka_kind: domain\nkalka_domain: library.loans\nkalka_parent: library\n---\n# Loans\n\n```glossary\nterm loan: One copy lent to one member\nterm fine: What a late copy costs\n```\n"
	projPlan  = "---\nkalka_parent: library.loans\n---\n# Renew online\n\n## Plan\n\nA loan is renewed online.\n\n```trace\nlane business\nstep B1: The member renews a loan\n  guards library#L1\n```\n"
)

func projectRepo(t *testing.T) (dir string, commit func()) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed")
	}
	repo := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@parcels.example", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = repo
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	dir = filepath.Join(repo, "plans with [odd] name")
	for name, text := range map[string]string{"library-domain.md": projRoot, "loans-domain.md": projLoans, "renew.md": projPlan} {
		writeFile(t, filepath.Join(dir, name), text)
	}
	run("init", "-q")
	commit = func() { run("add", "-A"); run("commit", "-qm", "one") }
	commit()
	return dir, commit
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func check1(t *testing.T, args ...string) (string, int) {
	t.Helper()
	var out, errb bytes.Buffer
	code := Run(append([]string{"check"}, args...), nil, &out, &errb)
	return out.String() + errb.String(), code
}

// Domains of a project folder have no version (spec 14.1): a change in
// place keeps every plan checked, and --base says which plans use it.
//
// kalka: kalka.documents#pinned-reads, kalka.projects#history-is-git
func TestCheckBase(t *testing.T) {
	dir, commit := projectRepo(t)
	if out, code := check1(t, "--domain", dir, "--base", "HEAD", dir); code != 0 || out != "3 files checked: no problems\n" {
		t.Fatalf("nothing changed: %d %s", code, out)
	}
	// A term nobody uses.
	loans := filepath.Join(dir, "loans-domain.md")
	writeFile(t, loans, strings.Replace(projLoans, "What a late copy costs", "The price of a late copy", 1))
	if out, code := check1(t, "--domain", dir, "--base", "HEAD", dir); code != 0 || out != "3 files checked: no problems\n" {
		t.Fatalf("a word no plan uses: %d %s", code, out)
	}
	// A term the plan uses, and an invariant of the domain further up.
	writeFile(t, loans, strings.Replace(projLoans, "One copy lent to one member", "One copy lent for three weeks", 1))
	writeFile(t, filepath.Join(dir, "library-domain.md"), strings.Replace(projRoot, "lent to one member", "lent to one member at a time", 1))
	out, code := check1(t, "--domain", dir, "--base", "HEAD", filepath.Join(dir, "renew.md"))
	if code != 0 || strings.Count(out, "domain-newer") != 2 ||
		!strings.Contains(out, "since HEAD, library.loans changes term loan, which said: One copy lent to one member; it now says: One copy lent for three weeks") ||
		!strings.Contains(out, "since HEAD, library changes invariant L1") {
		t.Fatalf("%d %s", code, out)
	}
	if out, _ := check1(t, "--domain", dir, filepath.Join(dir, "renew.md")); out != "1 file checked: no problems\n" {
		t.Fatalf("without --base: %s", out)
	}
	commit()
	if out, _ := check1(t, "--domain", dir, "--base", "HEAD~1", dir); strings.Count(out, "domain-newer") != 2 {
		t.Fatalf("against the commit before: %s", out)
	}
	// An option is no commit, and neither is a word.
	for _, bad := range []string{"nope", "--help"} {
		if out, code := check1(t, "--base="+bad, dir); code != checkUsage || !strings.Contains(out, "names no commit") {
			t.Errorf("--base %s: %d %s", bad, code, out)
		}
	}
	if out, code := check1(t, "--base", "HEAD", t.TempDir()); code != checkUsage || !strings.Contains(out, "not a git repository") {
		t.Errorf("outside a repository: %d %s", code, out)
	}
}

// A pin without a version finds a document with neither team nor version,
// and only that; a team's document cannot have one (spec 14.1).
//
// kalka: kalka.projects#history-is-git
func TestPinWithoutVersion(t *testing.T) {
	for name, c := range map[string]struct{ domain, plan, want string }{
		"fits":                 {projRoot, "kalka_parent: library", ""},
		"the domain has one":   {strings.Replace(projRoot, "library\n", "library\nkalka_version: 2\n", 1), "kalka_parent: library", "domain-not-here"},
		"the domain has team":  {strings.Replace(projRoot, "library\n", "library\nkalka_team: lending\n", 1), "kalka_parent: library", "domain-not-here"},
		"a version it has not": {projRoot, "kalka_parent: lending/library@v1", "name it without one, kalka_parent: library"},
		"in a team":            {projRoot, "kalka_team: lending\nkalka_parent: library", "parent-invalid"},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, filepath.Join(dir, "library-domain.md"), c.domain)
			plan := filepath.Join(dir, "plan.md")
			writeFile(t, plan, "---\n"+c.plan+"\n---\n# Lend\n\n## Plan\n\nLend.\n")
			out, _ := check1(t, "--domain", dir, plan)
			if c.want == "" && out != "1 file checked: no problems\n" || !strings.Contains(out, c.want) {
				t.Errorf("want %q, got %s", c.want, out)
			}
		})
	}
}

// With --base, a stop whose step changed and that did not change itself is
// named.
func TestCheckBaseStops(t *testing.T) {
	dir, _ := projectRepo(t)
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=t", "-c", "user.email=t@parcels.example", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false"}, args...)...)
		cmd.Dir = dir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	if err := os.CopyFS(filepath.Join(dir, "seastar"), os.DirFS(filepath.Join("..", "..", "samples", "seastar"))); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "seastar", "sleep-when-idle.md")
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	writeFile(t, file, text)
	run("add", "-A")
	run("commit", "-qm", "two")
	named := func(file string) string {
		t.Helper()
		out, code := check1(t, "--domain", filepath.Join(dir, "seastar"), "--base", "HEAD", file)
		if code != 0 {
			t.Fatalf("%d %s", code, out)
		}
		var ids []string
		for _, l := range strings.Split(out, "\n") {
			if _, rest, ok := strings.Cut(l, "stop-older-than-step (MODEL44): stop "); ok {
				ids = append(ids, rest)
			}
		}
		return strings.Join(ids, "\n")
	}
	if got := named(file); got != "" {
		t.Errorf("nothing changed: %s", got)
	}
	c6 := strings.Replace(text, "step C6: Look for messages once more", "step C6: Look again", 1)
	const said = ": since HEAD, step C6 changed, which said: Look for messages once more; it now says: Look again; read the stop again"
	writeFile(t, file, c6)
	if got := named(file); got != "W6"+said+"\nV1"+said+"\nV3"+said {
		t.Errorf("C6 changed: %s", got)
	}
	writeFile(t, file, strings.Replace(c6, "stop W6: One last look", "stop W6: A last look", 1))
	if got := named(file); got != "V1"+said+"\nV3"+said {
		t.Errorf("W6 changed too: %s", got)
	}
	// A line of the step counts, and its ref does not.
	writeFile(t, file, strings.Replace(strings.Replace(text, "reactor.cc#L3076", "reactor.cc#L99", 1), "  requires marked\n", "", 1))
	if got := named(file); got != "W5: since HEAD, step C5 changed, which no longer says: requires marked; read the stop again\nV2: since HEAD, step C5 changed, which no longer says: requires marked; read the stop again" {
		t.Errorf("a line changed: %s", got)
	}
	// A plan without a kalka_id is known by its path; one with it, wherever it goes.
	moved := filepath.Join(dir, "seastar", "idle.md")
	id := strings.Replace(c6, "kalka_kind: blueprint\n", "kalka_kind: blueprint\nkalka_id: 6f1e4a8e-2b7a-4c59-9d0a-3d9f3f0a7c11\n", 1)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	writeFile(t, moved, id)
	if got := named(moved); got != "" {
		t.Errorf("a plan that was not there: %s", got)
	}
	writeFile(t, file, strings.Replace(id, "Look again", "Look for messages once more", 1))
	if err := os.Remove(moved); err != nil {
		t.Fatal(err)
	}
	run("add", "-A")
	run("commit", "-qm", "three")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	writeFile(t, moved, id)
	if got := named(moved); strings.Count(got, said) != 3 {
		t.Errorf("a plan that moved: %s", got)
	}
}
