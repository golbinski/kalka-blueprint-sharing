package blueprint

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/rules"
)

const reminders = "```goals\ngoal G1: A member knows a day before that a loan ends\n```\n\n" +
	"```invariants\ninvariant N1: A member gets at most one email a day about the same loan\n```\n\n" +
	"## Plan\n\n```trace\nlane business\nstep B1: The member gets an email\n  realizes G1\nlane code\nstep C1: Leave out those reminded today\n  guards N1\n  why the job runs again\n  next C2\nstep C2: Send the emails\n  realizes B1\n  ref gh:src/remind.py#L1\n```\n\n"

func told(t *testing.T, block string) *Document {
	t.Helper()
	d, err := Parse([]byte("# Reminders\n\n" + reminders + "## The story\n\n```walkthrough\n" + block + "```\n"))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// found are the document's problems of a rule, as "stop: message".
func found(d *Document, rule string) []string {
	var out []string
	for _, p := range d.Problems() {
		if p.Rule == rule {
			out = append(out, p.Node+": "+p.Message)
		}
	}
	return out
}

func TestWalkthrough(t *testing.T) {
	d := told(t, "stop W1: The job starts again\n  says It may have stopped\n    halfway.\n  shows C1\n  shows N1\n  how The filter `runs` first.\nstop W2: Without it\n  says Two emails.\n  shows G1\n  without C1\n")
	ws := d.Walkthroughs()
	if len(ws) != 1 || len(ws[0].Stops) != 2 || ws[0].Title != "The story" || ws[0].Section != "the-story" {
		t.Fatalf("%+v", ws)
	}
	w1, w2 := ws[0].Stops[0], ws[0].Stops[1]
	if w1.Says != "It may have stopped halfway." || !slices.Equal(w1.Shows, []string{"C1", "N1"}) || w1.How != "The filter `runs` first." || !slices.Equal(w2.Without, []string{"C1"}) {
		t.Errorf("%+v\n%+v", w1, w2)
	}
	for _, p := range d.Problems() {
		if p.Rule != rules.NotPublished {
			t.Errorf("%s: %s", p.Rule, p.Message)
		}
	}
	if !d.HasAnchor("the-story#W2") || d.HasAnchor("plan#W2") {
		t.Error("a stop is a comment anchor under its own heading")
	}
	// Without a heading, the document names it.
	d, _ = Parse([]byte("```walkthrough\nstop W1: A\n  says B\n```\n\n# Late title\n"))
	if w := d.Walkthroughs()[0]; w.Title != "Late title" || w.Section != "" {
		t.Errorf("%+v", w)
	}
}

func TestWalkthroughRules(t *testing.T) {
	long := strings.Repeat("a", 401)
	var many strings.Builder
	for i := range 41 {
		fmt.Fprintf(&many, "stop S%d: A\n  says B\n  shows C1\n", i)
	}
	const ok = "  says B\n  shows C1\n"
	for _, c := range []struct{ name, block, rule, want string }{
		{"a name nothing has", "stop W1: A\n  says B\n  shows C12\n", rules.UnknownStep, "W1: walkthrough 1, stop W1: shows C12, which is no step, goal or invariant of this document"},
		{"another case", "stop W1: A\n  says B\n  shows c1\n", rules.UnknownStep, "W1: walkthrough 1, stop W1: shows c1, which is no step, goal or invariant of this document; did you mean C1?"},
		{"without a goal", "stop W1: A\n" + ok + "  without G1\n", rules.UnknownStep, "W1: walkthrough 1, stop W1: without names G1, which is not a step of this document"},
		{"no story", "stop W1: A\n  shows C1\n", rules.StopIncomplete, "W1: walkthrough 1, stop W1: the stop has no says; tell in a few sentences what happens here"},
		{"shows nothing", "stop W1: A\n  says B\n", rules.StopIncomplete, "W1: walkthrough 1, stop W1: the stop shows nothing, so nobody can check it; name the step, goal or invariant it is about with shows"},
		{"twice", "stop W1: A\n" + ok + "  shows C1\n", rules.ReferenceRepeated, "W1: walkthrough 1, stop W1: shows names C1 twice"},
		{"a long story", "stop W1: A\n  shows C1\n  says " + long + "\n", rules.TextTooLong, "W1: walkthrough 1, stop W1: says has 401 characters; keep it under 400, or make two stops of it"},
		{"too many", many.String(), rules.TooManyItems, ": walkthrough 1: 41 stops; at most 40 are read, so tell the rest in a second walkthrough"},
		{"empty", "", rules.BlockEmpty, ": walkthrough 1: the block is empty; write stop W1: <what happens>, with says and shows under it"},
		{"a stop and a step", "stop C2: A\n" + ok, rules.NameUsedTwice, "C2: C2 is already a name"},
		{"two stops", "stop W1: A\n" + ok + "stop W1: B\n" + ok, rules.NameUsedTwice, "W1: walkthrough 1, stop W1: W1 is already a name"},
		{"says twice", "stop W1: A\n" + ok + "  says C\n", rules.KeywordRepeated, "says is written once per stop"},
	} {
		if got := found(told(t, c.block), c.rule); len(got) != 1 || !strings.Contains(got[0], c.want) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	// A trace with an error is not read, so its steps are not called unknown.
	d, _ := Parse([]byte(strings.Replace("# R\n\n"+reminders, "  next C2\n", "  next C9\n", 1) + "```walkthrough\nstop W1: A\n  says B\n  shows C1\n  without C2\n```\n"))
	if got := found(d, rules.UnknownStep); len(got) != 1 || strings.Contains(got[0], "walkthrough") {
		t.Errorf("a trace with an error: %q", got)
	}
}
