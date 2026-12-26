package check_test

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/docfolder"
	"github.com/golbinski/kalka/internal/rules"
)

const seastar = "../../samples/seastar"

func seastarWith(t *testing.T, edit func(string) string) check.Result {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(seastar, "sleep-when-idle.md"))
	if err != nil {
		t.Fatal(err)
	}
	d, err := bp.Parse([]byte(edit(string(raw))))
	if err != nil {
		t.Fatal(err)
	}
	f := docfolder.New(seastar)
	return check.Document(d, check.Options{Domains: f.Tree(), Docs: f})
}

func rulesOf(r check.Result, rule string) []string {
	var out []string
	for _, p := range r.Problems {
		if p.Rule == rule {
			out = append(out, p.Message)
		}
	}
	return out
}

func finds(s check.Stop) string {
	var out []string
	for _, f := range s.Finds {
		out = append(out, f.Item+" "+f.Text)
	}
	return strings.Join(out, "; ")
}

// What the trace has without a step is what it has when the plan removes
// the step, and it belongs to the stop.
func TestWithout(t *testing.T) {
	const (
		loop = "C1 → C3 → C4 → C5 → C9 → back C1 → C3 → C4 → C5"
		c8   = loop + " → C6 → C7 → C8"
	)
	for step, want := range map[string]string{
		"C1": "", "C3": "", "C8": "", "C9": "",
		"C2": "B2 unrealized: no step below realizes it",
		"C4": "C5 unestablished marked: not true on " + loop,
		"C5": "C6 unestablished seen: not true on " + loop + " → C6; C8 unestablished seen: not true on " + c8,
		"C6": "C8 unestablished empty: not true on " + c8,
		"C7": "C8 unestablished agreed: not true on " + c8,
	} {
		r := seastarWith(t, func(s string) string { return strings.Replace(s, "without C6", "without "+step, 1) })
		v3 := r.Walkthroughs[1].Stops[2]
		if got := finds(v3); got != want {
			t.Errorf("without %s: %s, want %s", step, got, want)
		}
		if n := len(rulesOf(r, rules.WithoutFindsNothing)); (n == 1) != (want == "") {
			t.Errorf("without %s: %d without-finds-nothing", step, n)
		}
		for _, d := range slices.Concat(r.Divergences...) {
			if !d.Quiet() {
				t.Errorf("without %s, the plan itself has %s", step, d.Text())
			}
		}
	}
}

func TestWalkthroughResolved(t *testing.T) {
	r := seastarWith(t, func(s string) string { return s })
	w, v := r.Walkthroughs[0], r.Walkthroughs[1]
	if s := w.Stops[2].Shows[0]; s.Kind != check.ShownInvariant || s.From != "shards" || s.Text != "A shard never sleeps while a message is waiting for it" {
		t.Errorf("%+v", s)
	}
	if len(w.NotTold) != 1 || w.NotTold[0].ID != "C2" || len(v.NotTold) != 1 {
		t.Errorf("not told %v", w.NotTold)
	}
	var picture []string
	for _, g := range w.Picture {
		ids := []string{g.ID}
		for _, s := range g.Steps {
			ids = append(ids, s.ID)
		}
		picture = append(picture, strings.Join(ids, " "))
	}
	if got := strings.Join(picture, ", "); got != "B1 C1 C3, B2 C2, B3 C4 C5 C6 C7, B4 C8 C9" {
		t.Errorf("picture %s", got)
	}
	// A step above tells the steps that realize it.
	r = seastarWith(t, func(s string) string { return strings.Replace(s, "  shows C1\n", "  shows B2\n  shows C1\n", 1) })
	if s := r.Walkthroughs[0].Stops[0].Shows[0]; !slices.Equal(s.Realized, []string{"C2"}) || !slices.Equal(s.Tells, []string{"C2"}) {
		t.Errorf("%+v", s)
	}
	if got := rulesOf(r, rules.StepsNotTold); len(got) != 0 {
		t.Errorf("%q", got)
	}
}

// The library example of docs/guide/walkthrough.md: without the filter, no
// step guards the invariant any more.
func TestWithoutGuard(t *testing.T) {
	plan := fenced("invariants", "invariant N1: A member gets one email a day\n") +
		fenced("trace", "lane business\nstep B1: The member gets an email\nlane code\nstep C1: Leave out those reminded\n  guards N1\n  why the job runs again\n  next C2\nstep C2: Send\n  realizes B1\n")
	d := parsed(t, "", plan+fenced("walkthrough", "stop V1: Everybody gets it again\n  says The job starts over.\n  shows N1\n  without C1\n"))
	r := check.Document(d, check.Options{})
	if got := finds(r.Walkthroughs[0].Stops[0]); got != "N1 invariant-unguarded: no trace step guards it" {
		t.Error(got)
	}
	if got := rulesOf(r, rules.InvariantUnguarded); len(got) != 0 {
		t.Errorf("the plan has the step: %q", got)
	}
	if got := rulesOf(r, rules.StepsNotTold); len(got) != 0 {
		t.Errorf("no stop shows a step of the trace: %q", got)
	}
}

func TestStopReferences(t *testing.T) {
	for ref, want := range map[string]string{
		"shards#S9": "unknown-invariant stop W3: shows shards#S9: shards has no invariant S9",
		"parent#G1": "parent-reference-without-parent",
		"other#S1":  "unknown-invariant stop W3: shows other#S1",
	} {
		r := seastarWith(t, func(s string) string { return strings.Replace(s, "shows shards#S1", "shows "+ref, 1) })
		var got []string
		for _, p := range r.Problems {
			if p.Severity.Problem() {
				got = append(got, p.Rule+" "+p.Message)
			}
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], want) {
			t.Errorf("%s: %q, want %s", ref, got, want)
		}
	}
}

var walkBlock = regexp.MustCompile("(?ms)^```walkthrough\n.*?^```\n")

// A walkthrough claims nothing: without them, every document has the same
// findings.
//
// kalka: kalka.language#story-claims-nothing
func TestStoryClaimsNothing(t *testing.T) {
	about := []string{rules.StopIncomplete, rules.WithoutFindsNothing, rules.StepsNotTold, rules.StopOlderThanStep}
	stories := 0
	for _, root := range []string{"../../samples", "../../design"} {
		f := docfolder.New(root)
		o := check.Options{Domains: f.Tree(), Docs: f}
		say := func(text string) string {
			d, err := bp.Parse([]byte(text))
			if err != nil {
				t.Fatal(err)
			}
			stories += len(d.Walkthroughs())
			r := check.Document(d, o)
			var b strings.Builder
			for _, p := range r.Problems {
				if !slices.Contains(about, p.Rule) {
					b.WriteString(p.Rule + " " + p.Node + " " + p.Message + "\n")
				}
			}
			for _, ds := range r.Divergences {
				for _, d := range ds {
					b.WriteString(d.Node + " " + d.Text() + "\n")
				}
			}
			return b.String()
		}
		err := filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || filepath.Ext(p) != ".md" {
				return err
			}
			raw, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text := strings.ReplaceAll(string(raw), "\r\n", "\n")
			if bare := walkBlock.ReplaceAllStringFunc(text, func(s string) string { return strings.Repeat("\n", strings.Count(s, "\n")) }); bare != text {
				if a, b := say(text), say(bare); a != b {
					t.Errorf("%s:\n%s\nwithout its walkthroughs\n%s", p, a, b)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if stories < 2 {
		t.Errorf("only %d walkthroughs were looked at", stories)
	}
}
