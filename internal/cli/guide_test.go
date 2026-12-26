package cli

// The agent guide is all an agent may have to go by, so it is held to the
// program (spec 6.13).

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/rules"
	"github.com/golbinski/kalka/skills"
)

func skill(t *testing.T, name string) string {
	t.Helper()
	b, err := skills.Files.ReadFile(name + "/" + skills.FileName)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// fences are a skill's Markdown examples.
func fences(t *testing.T, text string) []string {
	t.Helper()
	var out []string
	for _, m := range regexp.MustCompile("(?s)\n(`{4,5})markdown\n(.*?)\n(`{4,5})\n").FindAllStringSubmatch(text, -1) {
		if m[1] != m[3] {
			t.Fatalf("a fence of %d ends with %d", len(m[1]), len(m[3]))
		}
		out = append(out, m[2]+"\n")
	}
	return out
}

func TestGuideExamples(t *testing.T) {
	t.Setenv("KALKA_CONFIG_DIR", t.TempDir())
	x := fences(t, string(skills.Guide()))
	if len(x) != 4 {
		t.Fatalf("%d examples", len(x))
	}
	dir := t.TempDir()
	domain := func(front, terms string) string {
		return "---\nkalka_kind: domain\n" + front + "---\n\n# Words\n\n```glossary\n" + terms + "```\n"
	}
	for name, text := range map[string]string{
		// The goals and the invariants are those the trace names.
		"fragments.md": "---\nkalka_parent: library.loans\nrepo: example/library\n---\n\n# Notices\n\n## Plan\n\n" + x[0] + "\n" + x[1],
		"plan.md":      x[2],
		"loans.md":     x[3],
		"library.md":   domain("kalka_domain: library\n", "term member: A person who may borrow\n"),
		"members.md":   domain("kalka_domain: library.members\nkalka_parent: library\n", "term card: What a member shows at the desk\n"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	code, out, _ := runCLI("check", dir)
	if code != checkClean {
		t.Errorf("exit %d\n%s", code, out)
	}
	var r checkOutput
	_, js, _ := runCLI("check", "--json", dir)
	if err := json.Unmarshal([]byte(js), &r); err != nil || len(r.Files) != 5 {
		t.Fatalf("%v, %d files", err, len(r.Files))
	}
	for _, f := range r.Files {
		if name := filepath.Base(f.File); (name == "plan.md" || name == "fragments.md") && (len(f.Traces) != 1 || !f.Traces[0].Valid) {
			t.Errorf("%s has no valid trace", name)
		}
	}
}

// The example of the walkthrough skill stands in a document that has the
// trace: the one of the guide's page about an existing system.
func TestWalkthroughSkillExample(t *testing.T) {
	t.Setenv("KALKA_CONFIG_DIR", t.TempDir())
	page, err := os.ReadFile(filepath.Join("..", "..", "docs", "guide", "existing-system.md"))
	if err != nil {
		t.Fatal(err)
	}
	plan, x := fences(t, string(page)), fences(t, skill(t, "kalka-walkthrough"))
	if len(plan) != 1 || len(x) != 1 {
		t.Fatalf("%d plans, %d examples", len(plan), len(x))
	}
	file := filepath.Join(t.TempDir(), "reminders.md")
	said := func(text string) string {
		if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		_, out, errs := runCLI("check", file)
		return out + errs
	}
	if with, before := said(plan[0]+"\n"+x[0]), said(plan[0]); with != before {
		t.Errorf("with the example:\n%s\nwithout:\n%s", with, before)
	}
	if d, err := bp.Parse([]byte(plan[0] + "\n" + x[0])); err != nil || len(d.Walkthroughs()) != 1 || len(d.Walkthroughs()[0].Stops) != 1 {
		t.Errorf("the example is no walkthrough with a stop (%v)", err)
	}
}

// Every name the skills use exists, and every keyword is in the guide.
func TestGuideNames(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "language", "words.json"))
	if err != nil {
		t.Fatal(err)
	}
	var words struct {
		Keywords []string          `json:"keywords"`
		Classes  map[string]string `json:"classes"`
	}
	if err := json.Unmarshal(raw, &words); err != nil {
		t.Fatal(err)
	}
	guide := string(skills.Guide())
	var help bytes.Buffer
	usage(&help)

	for _, k := range words.Keywords {
		if !regexp.MustCompile("(?m)`" + k + "\\b|^ *" + k + " ").MatchString(guide) {
			t.Errorf("the guide does not name the keyword %s", k)
		}
	}
	// The table of a step's attributes names keywords alone.
	for _, row := range regexp.MustCompile("(?m)^\\| (`.*?) \\|").FindAllStringSubmatch(guide, -1) {
		for _, m := range regexp.MustCompile("`([a-z]+)").FindAllStringSubmatch(row[1], -1) {
			if !slices.Contains(append(words.Keywords, "modified", "removed"), m[1]) {
				t.Errorf("%s is no keyword", m[1])
			}
		}
	}
	for _, text := range []string{guide, skill(t, "kalka-review"), skill(t, "kalka-walkthrough")} {
		commands := regexp.MustCompile("(?:`|```sh\n)kalka ([a-z][a-z-]*)([^`\n]*)").FindAllStringSubmatch(text, -1)
		if len(commands) < 4 {
			t.Errorf("%d commands found", len(commands))
		}
		for _, m := range commands {
			if _, ok := commandByName(m[1]); !ok {
				t.Errorf("no command kalka %s", m[1])
			}
			if m[1] == "team" && !strings.Contains(help.String(), strings.Fields(m[2])[0]) {
				t.Errorf("no command kalka team%s", m[2])
			}
		}
		for _, o := range regexp.MustCompile(`--[a-z][a-z-]+`).FindAllString(text, -1) {
			if !strings.Contains(help.String(), o) {
				t.Errorf("no option %s", o)
			}
		}
		// A name in code with a dash is a rule, a class of divergence or a skill.
		for _, m := range regexp.MustCompile("`([a-z]+(?:-[a-z]+)+)`").FindAllStringSubmatch(text, -1) {
			_, rule := rules.Lookup(m[1])
			_, class := words.Classes[m[1]]
			if !rule && !class && !slices.Contains([]string{"call-list", "kalka-walkthrough"}, m[1]) {
				t.Errorf("%s is neither a rule nor a class", m[1])
			}
		}
	}
	for _, q := range check.Questions {
		if !strings.Contains(guide, "`"+q.Name+"`") {
			t.Errorf("the guide does not name the question %s", q.Name)
		}
	}
	for _, s := range []bp.Severity{bp.Blocking, bp.Error, bp.Warning, bp.Unchecked, bp.Note} {
		if !strings.Contains(guide, "`"+string(s)+"`") {
			t.Errorf("the guide does not say what to do about %s", s)
		}
	}
}

// What the guide holds is read into every session that uses it, so a new
// part has to earn its place.
func TestGuideLength(t *testing.T) {
	if n := len(strings.Fields(string(skills.Guide()))); n >= 2000 {
		t.Errorf("the guide has %d words; keep it under 2,000", n)
	}
}

// Each skill can be used unchanged: frontmatter with its name, that of its
// folder, and a description.
func TestSkillFrontmatter(t *testing.T) {
	for _, name := range []string{"kalka", "kalka-review", "kalka-walkthrough"} {
		d, err := bp.Parse([]byte(skill(t, name)))
		if err != nil || d.Blocked() {
			t.Fatalf("%s: %v", name, err)
		}
		if v, _ := d.Frontmatter().Get("name"); v != name {
			t.Errorf("%s is named %q", name, v)
		}
		if v, _ := d.Frontmatter().Get("description"); v == "" {
			t.Errorf("%s has no description", name)
		}
	}
}
