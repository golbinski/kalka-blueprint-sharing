package blueprint

import (
	"fmt"
	"iter"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/golbinski/kalka/internal/rules"
)

// WalkthroughInfo is the first word of a walkthrough block's fence (spec
// 6.23).
const WalkthroughInfo = "walkthrough"

// Limits of a walkthrough (spec 6.23).
const (
	MaxStops     = 40
	advisedStory = 400
)

// Kinds are the kinds of typed block kalka reads: the first word of their
// fences. testdata/language/words.json holds the app and the site to them.
var Kinds = []string{GoalsInfo, InvariantsInfo, GlossaryInfo, TraceInfo, WalkthroughInfo}

// Walkthrough is one way through the document's traces, told as a story. It
// claims nothing: no other finding about the document depends on it.
type Walkthrough struct {
	// Index is its position among the document's walkthroughs, Line the file
	// line of its opening fence.
	Index int
	Line  int
	// Section and Title are the slug and the text of the nearest heading
	// above it; without one, Title is the document's.
	Section string
	Title   string
	Stops   []Stop
}

// Stop is one stop of a walkthrough.
type Stop struct {
	ID   string
	Text string
	Says string
	// Shows are the references of what the stop is about, as written: a step,
	// a goal or an invariant.
	Shows []string
	How   string
	// Without are the steps the story takes away.
	Without []string
	Line    int
	// refAt is the line of each shows and without; said its lines without
	// their layout, to tell whether it changed.
	refAt map[string]int
	said  []string
}

// ShowsLine is the line of the stop's shows or without ref, or its own.
func (s Stop) ShowsLine(ref string) int {
	if l, ok := s.refAt[ref]; ok {
		return l
	}
	return s.Line
}

// Same reports whether the stop is written the same in another version.
func (s Stop) Same(o Stop) bool { return slices.Equal(s.said, o.said) }

// Steps are the names of steps the stop may name, each once: what it shows
// without a document before it, and what it takes away.
func (s Stop) Steps() []string {
	var out []string
	for _, r := range slices.Concat(s.Shows, s.Without) {
		if !strings.Contains(r, "#") && !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// Walkthroughs returns the document's walkthroughs, in order.
func (d *Document) Walkthroughs() []Walkthrough { return d.walkthroughs }

// Stop returns the document's stop with this id, or nil.
func (d *Document) Stop(id string) *Stop {
	for i := range d.walkthroughs {
		for j := range d.walkthroughs[i].Stops {
			if s := &d.walkthroughs[i].Stops[j]; s.ID == id {
				return s
			}
		}
	}
	return nil
}

// HasStop reports whether slug#id names a stop under that heading: a
// comment anchor.
func (d *Document) HasStop(slug, id string) bool {
	return slices.ContainsFunc(d.walkthroughs, func(w Walkthrough) bool {
		return w.Section == slug && slices.ContainsFunc(w.Stops, func(s Stop) bool { return s.ID == id })
	})
}

// Step returns the document's trace step with this id and its trace, or nil.
func (d *Document) Step(id string) (*Trace, *TraceNode) {
	for i := range d.traces {
		if n := d.traces[i].Node(id); n != nil {
			return &d.traces[i], n
		}
	}
	return nil, nil
}

// buildWalkthroughs reads the walkthrough blocks and checks what needs no
// other document. It comes after the blocks whose names it uses.
func (d *Document) buildWalkthroughs(fences []fence) {
	first := map[string]int{}
	for _, f := range fences {
		if f.word != WalkthroughInfo {
			continue
		}
		w := Walkthrough{Index: len(d.walkthroughs), Line: f.line, Title: d.Title()}
		if h := d.sectionHeading(f.line); h != nil {
			w.Section, w.Title = h.Slug, h.Text
		}
		p := &langParser{lang: walkthroughLang, base: f.line}
		p.fence(f.info, f.raw)
		items := p.parse(f.source)
		if len(items) == 0 && len(p.errors) == 0 {
			p.fail(rules.BlockEmpty, "", f.line, "the block is empty; write stop W1: <what happens>, with says and shows under it")
		}
		if len(items) > MaxStops {
			p.warn(rules.TooManyItems, "", f.line, "%d stops; at most %d are read, so tell the rest in a second walkthrough", len(items), MaxStops)
			items = items[:MaxStops]
		}
		for _, it := range items {
			if l, dup := first[it.Name]; dup {
				p.twice(it.Name, it.Line, l)
				continue
			}
			first[it.Name] = it.Line
			w.Stops = append(w.Stops, d.stop(p, it))
		}
		d.walkthroughs = append(d.walkthroughs, w)
		d.blockProblems(fmt.Sprintf("walkthrough %d", w.Index+1), "stop ", p.errors, p.warns)
	}
}

// stop reads one stop.
func (d *Document) stop(p *langParser, it langItem) Stop {
	s := Stop{ID: it.Name, Text: it.Text, Says: it.one("says"), How: it.one("how"), Line: it.Line, refAt: map[string]int{}, said: it.said()}
	broken := slices.ContainsFunc(p.errors, func(e TraceError) bool { return e.Node == it.Name })
	long := func(what, text string, most int) {
		if n := utf8.RuneCountInString(text); n > most {
			p.warn(rules.TextTooLong, s.ID, s.Line, "%s has %d characters; keep it under %d, or make two stops of it", what, n, most)
		}
	}
	long("the text", s.Text, advisedText)
	long("says", s.Says, advisedStory)
	long("how", s.How, advisedStory)
	for _, a := range it.Attrs {
		into := &s.Shows
		switch a.Keyword {
		case "shows":
		case "without":
			into = &s.Without
		default:
			continue
		}
		if slices.Contains(*into, a.Value) {
			p.warn(rules.ReferenceRepeated, s.ID, a.Line, "%s names %s twice", a.Keyword, a.Value)
			continue
		}
		*into = append(*into, a.Value)
		if _, ok := s.refAt[a.Value]; !ok {
			s.refAt[a.Value] = a.Line
		}
		if a.Keyword == "without" {
			if _, n := d.Step(a.Value); n == nil && !d.HasBrokenTrace() {
				p.fail(rules.UnknownStep, s.ID, a.Line, "without names %s, which is not a step of this document%s", a.Value, CaseHint(a.Value, "", d.stepIDs()))
			}
			continue
		}
		switch r, ok := ParseInvRef(a.Value); {
		case !ok:
			p.fail(rules.ReferenceWithSpaces, s.ID, a.Line, "shows names a step, goal or invariant by its id (C1), as parent#<id> or as <domain>#<id> (library#L1), not %q", a.Value)
		case r.Domain == "" && !d.shown(a.Value) && !d.HasBrokenTrace():
			// The step may be in a trace that could not be read.
			p.fail(rules.UnknownStep, s.ID, a.Line, "shows %s, which is no step, goal or invariant of this document%s", a.Value, CaseHint(a.Value, "", d.showable()))
		}
	}
	if !broken {
		switch {
		case s.Says == "" && len(s.Shows) == 0:
			p.warn(rules.StopIncomplete, s.ID, s.Line, "the stop has no says and shows nothing; tell the story in says, and name in shows the step, goal or invariant it is about")
		case s.Says == "":
			p.warn(rules.StopIncomplete, s.ID, s.Line, "the stop has no says; tell in a few sentences what happens here")
		case len(s.Shows) == 0:
			p.warn(rules.StopIncomplete, s.ID, s.Line, "the stop shows nothing, so nobody can check it; name the step, goal or invariant it is about with shows")
		}
	}
	return s
}

func (d *Document) shown(id string) bool {
	_, n := d.Step(id)
	return n != nil || d.Goal(id) != nil || d.Invariant(id) != nil
}

func (d *Document) stepIDs() iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, t := range d.traces {
			for _, n := range t.Nodes {
				if !yield(n.ID) {
					return
				}
			}
		}
	}
}

// showable are the names of the document's steps, goals and invariants.
func (d *Document) showable() iter.Seq[string] {
	return func(yield func(string) bool) {
		for _, names := range []iter.Seq[string]{d.stepIDs(), d.GoalIDs(), d.InvariantIDs()} {
			for n := range names {
				if !yield(n) {
					return
				}
			}
		}
	}
}

// StopRefs are the references of the stops that name another document's
// goal or invariant, one for each stop.
func (d *Document) StopRefs() []InvUse {
	var out []InvUse
	for _, w := range d.walkthroughs {
		for _, s := range w.Stops {
			for _, r := range s.Shows {
				if ref, ok := ParseInvRef(r); ok && d.ownRef(ref).Domain != "" {
					out = append(out, InvUse{Ref: ref, Text: r, Line: s.ShowsLine(r), Stop: s.ID})
				}
			}
		}
	}
	return out
}

// Without is the document as if these steps had change removed: the flow
// goes through them, and they do nothing (docs/trace.md, 5.5). Only its
// traces and what is computed from them differ.
func (d *Document) Without(steps []string) *Document {
	out := *d
	out.traces = slices.Clone(d.traces)
	for i := range out.traces {
		t := &out.traces[i]
		if !slices.ContainsFunc(steps, func(id string) bool { return t.Node(id) != nil }) {
			continue
		}
		t.Nodes = slices.Clone(t.Nodes)
		for _, id := range steps {
			if n := t.Node(id); n != nil {
				n.Change = ChangeRemoved
			}
		}
		t.Assumes = assumptions(t)
		t.Divergences = append(divergences(t), contractDivergences(t)...)
		t.InFlowOrder(t.Divergences)
	}
	return &out
}

// said are the item's text and lines without their layout, in no order but
// for ref: what a reader would call the item. The text comes first.
func (it *langItem) said() []string {
	var lines []string
	for _, a := range it.Attrs {
		if a.Keyword == "ref" {
			continue
		}
		l := a.Keyword + " " + a.Value
		if a.Label != "" {
			l += ": " + a.Label
		}
		lines = append(lines, l)
	}
	slices.Sort(lines)
	return append([]string{it.Text}, lines...)
}

// Since are the text and lines that only old, the step in an earlier version,
// has, and those that only the step has. ref is no part of it: code moves
// without the step meaning anything else.
func (n *TraceNode) Since(old *TraceNode) (was, is []string) {
	return less(old.said, n.said), less(n.said, old.said)
}

func less(a, b []string) []string {
	var out []string
	for _, l := range a {
		if !slices.Contains(b, l) {
			out = append(out, l)
		}
	}
	return out
}
