package check

import (
	"fmt"
	"slices"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/rules"
)

// Walkthroughs (spec 6.23): one way through a trace, told as a story. They
// claim nothing, so nothing here changes what the other checks find; what a
// stop finds without a step belongs to the stop.

// Walkthrough is a walkthrough with everything its stops name resolved.
type Walkthrough struct {
	Index   int    `json:"index"`
	Line    int    `json:"line"`
	Section string `json:"section,omitempty"`
	Title   string `json:"title,omitempty"`
	Stops   []Stop `json:"stops"`
	// Picture are the steps of the traces it is about, in the lane that the
	// document's walkthroughs tell, by the step of the first lane they
	// realize.
	Picture []PictureGroup `json:"picture,omitempty"`
	// NotTold are the steps of those traces that no walkthrough of the
	// document tells (steps-not-told).
	NotTold []StepName `json:"not_told,omitempty"`
}

// Stop is one stop, as the page shows it.
type Stop struct {
	ID   string `json:"id"`
	Text string `json:"text"`
	Line int    `json:"line"`
	Says string `json:"says,omitempty"`
	How  string `json:"how,omitempty"`
	// Shows is what it is about, Without the steps it takes away, and Finds
	// what the trace then has that it does not have with them.
	Shows   []Shown    `json:"shows"`
	Without []Shown    `json:"without,omitempty"`
	Finds   []StopFind `json:"finds,omitempty"`
}

// Kinds of what a stop shows.
const (
	ShownStep      = "step"
	ShownGoal      = "goal"
	ShownInvariant = "invariant"
)

// Shown is what a reference of a stop names. Kind is "" for one that names
// nothing known here.
type Shown struct {
	Ref  string `json:"ref"`
	Kind string `json:"kind,omitempty"`
	ID   string `json:"id"`
	Text string `json:"text,omitempty"`
	// Trace is the index of a step's trace. Realized are the live steps
	// below that realize it, directly or through others, in block order, and
	// Tells the steps of the picture that it tells.
	Trace    int      `json:"trace,omitempty"`
	Realized []string `json:"realized,omitempty"`
	Tells    []string `json:"tells,omitempty"`
	// Section is the heading above an item of this document; From is the
	// domain node or the title of the plan node above that has it.
	Section string `json:"section,omitempty"`
	From    string `json:"from,omitempty"`
}

// StopFind is what a stop finds without its steps: a divergence, or an
// invariant that no step guards any more.
type StopFind struct {
	// Name is the class of the divergence, or the rule; Item the step or
	// the invariant it is about.
	Name string `json:"name"`
	Item string `json:"item"`
	// Text is what kalka check says of it, Meaning what the name means.
	Text    string `json:"text"`
	Meaning string `json:"meaning"`
}

// PictureGroup is a step of the first lane with the told steps that realize
// it; ID is "" for steps that realize none.
type PictureGroup struct {
	Trace int        `json:"trace"`
	ID    string     `json:"id,omitempty"`
	Text  string     `json:"text,omitempty"`
	Steps []StepName `json:"steps"`
}

// StepName is a step by its name and text.
type StepName struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// story reads the document's walkthroughs, and says what is wrong with them.
type story struct {
	doc  *bp.Document
	c    DomainContext
	plan []*bp.Document // the plan nodes above, root first
	divs [][]bp.Divergence
	// again is the document's divergences when it has other traces.
	again func(*bp.Document) [][]bp.Divergence
	// lane is, per trace, the lane that is told: the lowest a stop shows a
	// step of, -1 for none; told are the live steps of it that a stop tells.
	lane     []int
	told     map[string]bool
	problems []bp.Problem
}

func walkthroughs(doc *bp.Document, c DomainContext, g Glossary, divs [][]bp.Divergence, o Options) ([]Walkthrough, []bp.Problem) {
	ws := doc.Walkthroughs()
	if len(ws) == 0 {
		return nil, nil
	}
	x := &story{doc: doc, c: c, divs: divs, told: map[string]bool{}}
	x.plan, _, _ = PlanPath(doc, o.Docs)
	x.again = func(d *bp.Document) [][]bp.Divergence { return contractsIn(d, c, g, o.Docs).divs }
	x.problems = stopRefProblems(doc, c, o)
	x.tellings(ws)
	var out []Walkthrough
	for _, w := range ws {
		v := Walkthrough{Index: w.Index, Line: w.Line, Section: w.Section, Title: w.Title, Stops: []Stop{}}
		about := map[int]bool{}
		for _, s := range w.Stops {
			sv := Stop{ID: s.ID, Text: s.Text, Line: s.Line, Says: s.Says, How: s.How, Shows: []Shown{}}
			for _, r := range s.Shows {
				sv.Shows = append(sv.Shows, x.resolve(r))
			}
			for _, r := range s.Without {
				sv.Without = append(sv.Without, x.resolve(r))
			}
			for _, r := range slices.Concat(sv.Shows, sv.Without) {
				if r.Kind == ShownStep {
					about[r.Trace] = true
				}
			}
			sv.Finds = x.finds(s)
			v.Stops = append(v.Stops, sv)
		}
		for i := range doc.Traces() {
			if about[i] {
				v.Picture = append(v.Picture, x.picture(i)...)
				v.NotTold = append(v.NotTold, x.notTold(i)...)
			}
		}
		out = append(out, v)
	}
	x.sayNotTold()
	x.olderThanSteps(o)
	return out, x.problems
}

// tellings finds the lane told of each trace, and the steps told.
func (x *story) tellings(ws []bp.Walkthrough) {
	traces := x.doc.Traces()
	x.lane = make([]int, len(traces))
	for i := range x.lane {
		x.lane[i] = -1
	}
	var shown []string
	for _, w := range ws {
		for _, s := range w.Stops {
			for _, r := range s.Shows {
				if t, n := x.doc.Step(r); n != nil {
					x.lane[t.Index] = max(x.lane[t.Index], slices.Index(t.Lanes, n.Lane))
					shown = append(shown, r)
				}
			}
		}
	}
	for _, r := range shown {
		for _, id := range x.tells(r) {
			x.told[id] = true
		}
	}
}

// inLane are the live steps of the lane told of a trace.
func (x *story) inLane(t *bp.Trace) []bp.TraceNode {
	var out []bp.TraceNode
	for _, n := range t.Nodes {
		if x.lane[t.Index] >= 0 && n.Live() && n.Lane == t.Lanes[x.lane[t.Index]] {
			out = append(out, n)
		}
	}
	return out
}

// tells are the steps of the lane told that a stop tells by showing id: the
// step itself, and those that realize it, directly or through others.
func (x *story) tells(id string) []string {
	t, _ := x.doc.Step(id)
	if t == nil {
		return nil
	}
	var out []string
	for _, n := range x.inLane(t) {
		if n.ID == id || slices.Contains(t.Above(n.ID), id) {
			out = append(out, n.ID)
		}
	}
	return out
}

func (x *story) notTold(trace int) []StepName {
	var out []StepName
	for _, n := range x.inLane(&x.doc.Traces()[trace]) {
		if !x.told[n.ID] {
			out = append(out, StepName{n.ID, n.Text})
		}
	}
	return out
}

func (x *story) sayNotTold() {
	for i, t := range x.doc.Traces() {
		var ids []string
		for _, s := range x.notTold(i) {
			ids = append(ids, s.ID)
		}
		if len(ids) > 0 {
			x.problems = append(x.problems, bp.NewProblem(rules.StepsNotTold, t.Line, fmt.Sprintf("%s: no walkthrough tells %s; tell what the reader needs, and leave out the rest on purpose", t.Where(), strings.Join(ids, ", "))))
		}
	}
}

// picture groups the steps of the lane told by the first step of the first
// lane that each realizes, in the order of the trace.
func (x *story) picture(trace int) []PictureGroup {
	t := &x.doc.Traces()[trace]
	groups := map[string][]StepName{}
	for _, n := range x.inLane(t) {
		head := ""
		if x.lane[trace] > 0 {
			for _, up := range t.Above(n.ID) {
				if t.Node(up).Lane == t.Lanes[0] {
					head = up
					break
				}
			}
		}
		groups[head] = append(groups[head], StepName{n.ID, n.Text})
	}
	var out []PictureGroup
	for _, n := range t.Nodes {
		if g := groups[n.ID]; g != nil {
			out = append(out, PictureGroup{Trace: trace, ID: n.ID, Text: n.Text, Steps: g})
		}
	}
	if g := groups[""]; g != nil {
		out = append(out, PictureGroup{Trace: trace, Steps: g})
	}
	return out
}

// resolve finds what a stop's reference names.
func (x *story) resolve(ref string) Shown {
	out := Shown{Ref: ref, ID: ref[strings.LastIndex(ref, "#")+1:]}
	if t, n := x.doc.Step(ref); n != nil {
		out.Kind, out.Text, out.Trace, out.Section, out.Tells = ShownStep, n.Text, t.Index, t.Section, x.tells(ref)
		for _, m := range t.Nodes {
			if m.Live() && slices.Contains(t.Above(m.ID), ref) {
				out.Realized = append(out.Realized, m.ID)
			}
		}
		return out
	}
	r, ok := bp.ParseInvRef(ref)
	if !ok {
		return out
	}
	own := func(v *bp.Invariant) Shown {
		out.Kind, out.Text, out.Section = ShownInvariant, v.Statement, v.Section
		return out
	}
	switch {
	case r.Domain == "":
		if g := x.doc.Goal(r.ID); g != nil {
			out.Kind, out.Text, out.Section = ShownGoal, g.Text, g.Section
		} else if v := x.doc.Invariant(r.ID); v != nil {
			return own(v)
		}
	case r.IsParent():
		for _, a := range slices.Backward(x.plan) {
			if g := a.Goal(r.ID); g != nil {
				out.Kind, out.Text, out.From = ShownGoal, g.Text, a.Title()
				return out
			}
			if v := a.Invariant(r.ID); v != nil {
				out.Kind, out.Text, out.From = ShownInvariant, v.Statement, a.Title()
				return out
			}
		}
	default:
		if v := x.doc.ItemFor(r); v != nil {
			return own(v)
		}
		if n, _ := x.c.Lookup(r.Team, r.Domain); n != nil {
			if v := n.Invariant(r.ID); v != nil {
				if n == x.doc {
					return own(v)
				}
				out.Kind, out.Text, out.From = ShownInvariant, v.Statement, n.DomainName()
			}
		}
	}
	return out
}

// finds is what the traces have without the stop's steps and do not have
// with them: divergences, told apart by class, step and names, and own
// invariants that no step guards.
func (x *story) finds(s bp.Stop) []StopFind {
	if len(s.Without) == 0 || x.doc.HasBrokenTrace() || slices.ContainsFunc(s.Without, func(id string) bool { _, n := x.doc.Step(id); return n == nil }) {
		return nil
	}
	without := x.doc.Without(s.Without)
	key := func(d bp.Divergence) string { return d.Class + " " + d.Node + " " + strings.Join(d.Names, " ") }
	had := map[string]bool{}
	for _, ds := range x.divs {
		for _, d := range ds {
			had[key(d)] = true
		}
	}
	for _, v := range x.doc.Unguarded() {
		had[v.ID] = true
	}
	var out []StopFind
	for _, ds := range x.again(without) {
		for _, d := range ds {
			if d.Quiet() || had[key(d)] {
				continue
			}
			f := StopFind{Name: d.Class, Item: d.Node, Text: d.Text()}
			for _, c := range bp.Classes {
				if c.Name == d.Class {
					f.Meaning = c.Meaning
				}
			}
			out = append(out, f)
		}
	}
	for _, v := range without.Unguarded() {
		if !had[v.ID] {
			out = append(out, StopFind{Name: rules.InvariantUnguarded, Item: v.ID, Text: rules.InvariantUnguarded + ": no trace step guards it", Meaning: "No step names the invariant in `guards`, so the trace does not show where it is kept true."})
		}
	}
	if len(out) == 0 {
		p := bp.NewProblem(rules.WithoutFindsNothing, s.ShowsLine(s.Without[0]), fmt.Sprintf("stop %s: without %s, kalka finds nothing that it does not find with it; if the step is needed, let the trace say what for, with requires, ensures or guards", s.ID, strings.Join(s.Without, ", ")))
		p.Node = s.ID
		x.problems = append(x.problems, p)
	}
	return out
}

// olderThanSteps are the stops that did not change since the base, though a
// step they name did (stop-older-than-step).
func (x *story) olderThanSteps(o Options) {
	if o.Was == nil {
		return
	}
	for _, w := range x.doc.Walkthroughs() {
		for _, s := range w.Stops {
			old := o.Was.Stop(s.ID)
			if old == nil || !s.Same(*old) {
				continue
			}
			for _, id := range s.Steps() {
				_, now := x.doc.Step(id)
				_, before := o.Was.Step(id)
				if now == nil || before == nil {
					continue
				}
				was, is := now.Since(before)
				if len(was)+len(is) == 0 {
					continue
				}
				p := bp.NewProblem(rules.StopOlderThanStep, s.ShowsLine(id), fmt.Sprintf("stop %s: since %s, step %s changed%s; read the stop again", s.ID, o.BaseName, id, change(was, is)))
				p.Node = s.ID
				x.problems = append(x.problems, p)
			}
		}
	}
}

// change says what a step said and what it says now.
func change(was, is []string) string {
	a, b := strings.Join(was, ", "), strings.Join(is, ", ")
	switch {
	case a == "":
		return ", which now also says: " + b
	case b == "":
		return ", which no longer says: " + a
	}
	return ", which said: " + a + "; it now says: " + b
}

// stopRefProblems are the references of stops to other documents that name
// nothing: as for guards, but parent#<id> may name a goal too.
func stopRefProblems(doc *bp.Document, c DomainContext, o Options) []bp.Problem {
	var out []bp.Problem
	var up []bp.InvUse
	refs := slices.DeleteFunc(doc.StopRefs(), func(a bp.InvUse) bool {
		if a.Ref.IsParent() {
			up = append(up, a)
		}
		return a.Ref.IsParent()
	})
	for _, p := range invariantProblems(doc, c, o.Domains, refs) {
		if p.Rule != rules.InvariantGoneInNewer {
			out = append(out, p)
		}
	}
	path, missing, cycle := PlanPath(doc, o.Docs)
	if missing != "" || cycle || len(path) == 0 {
		return out
	}
	for _, a := range up {
		if !slices.ContainsFunc(path, func(d *bp.Document) bool { return d.Goal(a.Ref.ID) != nil || d.Invariant(a.Ref.ID) != nil }) {
			p := bp.NewProblem(rules.UnknownGoal, a.Line, fmt.Sprintf("stop %s: shows %s, and no plan node above, from %q up, has a goal or an invariant %s", a.Stop, a.Text, path[len(path)-1].Title(), a.Ref.ID))
			p.Node = a.Stop
			out = append(out, p)
		}
	}
	return out
}
