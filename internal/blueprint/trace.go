package blueprint

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark/ast"

	"github.com/golbinski/kalka/internal/rules"
)

// TraceInfo is the first word of a trace block's fence (docs/trace.md).
const TraceInfo = "trace"

// Limits of a trace block (docs/trace.md).
const (
	MaxTraceNodes     = 40
	AdvisedTraceNodes = 20
	MinTraceLanes     = 1
	MaxTraceLanes     = 5
	maxLaneName       = 40
	maxNodeID         = 32
	advisedText       = 100
	advisedWhy        = 300
	advisedLabel      = 40
)

// Values of a node's change key: what the plan does to the step. Absent
// means unchanged.
const (
	ChangeNew      = "new"
	ChangeModified = "modified"
	ChangeRemoved  = "removed"
)

// Divergence classes (docs/trace.md, 5). The library computes the graph classes;
// Unresolved and Stale depend on the reader's plugins and are added by the
// daemon.
const (
	DivImplementationOnly = "implementation-only"
	DivUnrealized         = "unrealized"
	DivMerged             = "merged"
	DivExpanded           = "expanded"
	DivScattered          = "scattered"
	DivReordered          = "reordered"
	DivSkipped            = "skipped"
	// The contract classes (docs/trace.md 5.5), computed only for a trace
	// that uses requires, ensures, ends or changes. DivUnguardedChange needs the
	// document's knowledge path, so the check package adds it.
	DivUnestablished   = "unestablished"
	DivDropped         = "dropped"
	DivUnguardedChange = "unguarded-change"
	DivPartlyReached   = "partly-reached"

	DivUnresolved = "unresolved"
	DivStale      = "stale"
)

// Trace is one trace block of the body. A block with errors has no nodes;
// it renders as code and never blocks a sync. Warnings leave it a trace.
type Trace struct {
	// Index is the block's position among the document's trace blocks.
	Index int `json:"index"`
	// Line is the file line of the opening fence.
	Line int `json:"line"`
	// Section is the slug of the nearest heading above the block (the
	// anchor prefix for its nodes); Title is that heading's text.
	Section string `json:"section,omitempty"`
	Title   string `json:"title,omitempty"`
	// Nested is set for a block inside a list or block quote.
	Nested   bool         `json:"nested,omitempty"`
	Source   string       `json:"source"`
	Lanes    []string     `json:"lanes,omitempty"`
	Nodes    []TraceNode  `json:"nodes,omitempty"`
	Errors   []TraceError `json:"errors,omitempty"`
	Warnings []TraceError `json:"warnings,omitempty"`
	// Notes are facts worth a look that are not mistakes (condition-without-text).
	Notes []TraceError `json:"notes,omitempty"`
	// Conditions are the names the steps' requires, ensures and ends use, in the
	// order the block first names them; Assumes, per lane, those the lane
	// needs and never establishes itself (docs/trace.md 3).
	Conditions  []Condition  `json:"conditions,omitempty"`
	Assumes     []Assumption `json:"assumes,omitempty"`
	Divergences []Divergence `json:"divergences,omitempty"`
}

// TraceNode is one step in one lane.
type TraceNode struct {
	ID       string      `json:"id"`
	Lane     string      `json:"lane"`
	Text     string      `json:"text"`
	Next     []TraceEdge `json:"next,omitempty"`
	Back     []TraceEdge `json:"back,omitempty"`
	Realizes []string    `json:"realizes,omitempty"`
	Ref      string      `json:"ref,omitempty"`
	Why      string      `json:"why,omitempty"`
	Change   string      `json:"change,omitempty"`
	// Guards are the invariants the step keeps true (spec 6.15): ids of the
	// document's own, or <domain>#<id>. The invariant rules resolve them.
	Guards []string `json:"guards,omitempty"`
	// Goals are the goals a step of the first lane realizes (spec 6.18):
	// a goal of the document by id, or parent#<id> for one of a plan node
	// above. The plan rules resolve them.
	Goals []string `json:"goals,omitempty"`
	// Requires and Ensures name the conditions that hold before the step
	// runs and once it is done; Changes the glossary terms it modifies.
	Requires []string `json:"requires,omitempty"`
	Ensures  []string `json:"ensures,omitempty"`
	// Ends names the conditions that no longer hold once it is done.
	Ends    []string `json:"ends,omitempty"`
	Changes []string `json:"changes,omitempty"`
	// Line is the file line where the node starts.
	Line int `json:"line"`
	// said are its text and lines but ref, to compare two versions of it.
	said []string
}

// Live reports whether the step exists after the plan.
func (n *TraceNode) Live() bool { return n.Change != ChangeRemoved }

// TraceEdge is a next or back edge, optionally labelled.
type TraceEdge struct {
	To    string `json:"to"`
	Label string `json:"label,omitempty"`
}

// TraceError is a validation error or warning: the rule, a file line, the
// node it concerns if any, and what to write instead.
type TraceError struct {
	Rule    string `json:"rule"`
	ID      string `json:"id"`
	Node    string `json:"node,omitempty"`
	Line    int    `json:"line"`
	Message string `json:"message"`
	// Fix is a suggested replacement, for the lexical rules.
	Fix *Fix `json:"fix,omitempty"`
	// Traits are the diagnostic's own (Problem.Traits).
	Traits rules.Trait `json:"-"`
}

func newTraceError(rule, node string, line int, msg string) TraceError {
	return TraceError{Rule: rule, ID: rules.Must(rule).ID, Node: node, Line: line, Message: msg}
}

// Divergence is a place where two lanes stop lining up. Node is the node
// the badge goes on; Nodes are the others involved, and Lane, for the
// classes that compare two lanes, is the other lane.
type Divergence struct {
	Class string   `json:"class"`
	Node  string   `json:"node"`
	Nodes []string `json:"nodes,omitempty"`
	Lane  string   `json:"lane,omitempty"`
	// Detail says more in words: the reason for Unresolved and Stale, and
	// for the contract classes what Names holds.
	Detail string `json:"detail,omitempty"`
	// Names are what a contract class is about: the conditions of
	// unestablished and dropped, and for
	// unguarded-change the invariant, then the terms changed.
	Names []string `json:"names,omitempty"`
	// Statement is what the invariant of unguarded-change says.
	Statement string `json:"statement,omitempty"`
	// Route is, for unestablished and partly-reached, one route on which the
	// problem happens (docs/trace.md 5.5).
	Route []RouteStep `json:"route,omitempty"`
}

// Valid reports whether the block passed validation.
func (t *Trace) Valid() bool { return len(t.Errors) == 0 }

// Node returns the node with the given id, or nil.
func (t *Trace) Node(id string) *TraceNode {
	for i := range t.Nodes {
		if t.Nodes[i].ID == id {
			return &t.Nodes[i]
		}
	}
	return nil
}

// Traces returns the body's trace blocks in document order.
func (d *Document) Traces() []Trace { return d.traces }

// HasNode reports whether a trace block under the section slug has a node
// with this id, which is what a §slug#node anchor needs.
func (d *Document) HasNode(slug, id string) bool {
	for i := range d.traces {
		t := &d.traces[i]
		if t.Section == slug && t.Node(id) != nil {
			return true
		}
	}
	return false
}

// HasAnchor reports whether an entry anchor (without §) names something
// in the body: a heading, and for slug#id a trace node, a condition, an
// invariant, a goal or a stop under it.
func (d *Document) HasAnchor(anchor string) bool {
	slug, id, hasID := strings.Cut(anchor, "#")
	if !d.HasSection(slug) {
		return false
	}
	return !hasID || d.HasNode(slug, id) || d.HasCondition(slug, id) || d.HasInvariant(slug, id) || d.HasGoal(slug, id) || d.HasStop(slug, id)
}

// fence is a typed block's fence (Kinds), found while parsing, before validation.
type fence struct {
	line   int    // file line of the opening fence
	info   string // the whole info string
	raw    string // the opening fence line as written
	word   string // its first word, one of Kinds
	nested bool
	source string
}

// findFences collects the typed blocks from a parsed
// part of the body. lineAt maps a byte offset of src to a 0-based line of
// the part, and keep filters by that line (to leave out the review log).
func findFences(root ast.Node, src []byte, lineAt func(int) int, base int, keep func(int) bool) []fence {
	var out []fence
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		fc, ok := n.(*ast.FencedCodeBlock)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		info, raw := "", ""
		if fc.Info != nil {
			info = strings.TrimSpace(string(fc.Info.Segment.Value(src)))
			a, b := fc.Info.Segment.Start, fc.Info.Segment.Stop
			for a > 0 && src[a-1] != '\n' {
				a--
			}
			for b < len(src) && src[b] != '\n' {
				b++
			}
			raw = strings.TrimRight(string(src[a:b]), "\r")
		}
		word, _, _ := strings.Cut(strings.ReplaceAll(info, "\t", " "), " ")
		if !slices.Contains(Kinds, word) {
			return ast.WalkSkipChildren, nil
		}
		var b strings.Builder
		open := -1
		lines := fc.Lines()
		for i := 0; i < lines.Len(); i++ {
			seg := lines.At(i)
			if i == 0 {
				open = lineAt(seg.Start) - 1
			}
			b.Write(seg.Value(src))
		}
		if open < 0 {
			open = lineAt(fc.Info.Segment.Start)
		}
		if !keep(open) {
			return ast.WalkSkipChildren, nil
		}
		out = append(out, fence{line: base + open + 1, info: info, raw: raw, word: word, nested: fc.Parent() != root, source: b.String()})
		return ast.WalkSkipChildren, nil
	})
	return out
}

// buildTraces validates the fences, places them in sections and computes
// divergences. Its errors and warnings are diagnostics of the document; a
// trace never blocks a sync (rules T…, which are not Blocks).
func (d *Document) buildTraces(fences []fence) {
	goals := goalNames(fences)
	for _, f := range fences {
		if f.word != TraceInfo {
			continue
		}
		t := parseTrace(f.source, f.line, f.info, f.raw, goals)
		t.Index, t.Line, t.Nested = len(d.traces), f.line, f.nested
		if h := d.sectionHeading(f.line); h != nil {
			t.Section, t.Title = h.Slug, h.Text
		} else if t.Valid() {
			t.Warnings = append(t.Warnings, newTraceError(rules.TraceWithoutHeading, "", f.line, "the block has no heading above it, so its steps cannot be commented on; put it under a heading"))
		}
		if t.Valid() {
			t.Divergences = append(divergences(&t), contractDivergences(&t)...)
			t.InFlowOrder(t.Divergences)
		}
		d.traces = append(d.traces, t)
	}
	for _, t := range d.traces {
		where := t.Where()
		for _, e := range slices.Concat(t.Errors, t.Warnings, t.Notes) {
			d.problems = append(d.problems, e.problem(where, "step "))
		}
	}
}

// claimant ends realizes-not-above's message with the step that realizes
// goal, if any.
func claimant(steps []TraceNode, goal string) string {
	for _, s := range steps {
		if slices.Contains(s.Goals, goal) {
			return ", such as " + s.ID + ", which realizes " + goal
		}
	}
	return ""
}

// problem is the diagnostic of a block's error or warning; where names the
// block, and what the kind of item a node is ("step ").
func (e TraceError) problem(where, what string) Problem {
	msg := where + ": " + e.Message
	if e.Node != "" {
		msg = where + ", " + what + e.Node + ": " + e.Message
	}
	p := NewProblem(e.Rule, e.Line, msg)
	p.Traits = e.Traits
	p.Node = e.Node
	p.Fix = e.Fix
	if e.Fix != nil {
		p.Column, p.EndLine, p.EndColumn = e.Fix.Column, e.Fix.EndLine, e.Fix.EndColumn
	}
	return p
}

// sectionHeading is the nearest heading above a body line, or nil.
// Headings after the review log do not cover lines before it.
func (d *Document) sectionHeading(line int) *Heading {
	var h *Heading
	for i := range d.headings {
		hh := &d.headings[i]
		if hh.Nested || hh.Line > line {
			continue
		}
		if d.hasLog && hh.Line < d.tailLine && line >= d.tailLine {
			continue // a heading before the log does not own text after it
		}
		h = hh
	}
	return h
}

var refFormRe = regexp.MustCompile(`^[a-z][a-z0-9+.-]*:\S+$`)

// parseTrace reads and validates one block (docs/trace.md, 4). The stages
// run in order, each only if the ones before found no error.
func parseTrace(src string, fenceLine int, info, raw string, goals map[string]bool) Trace {
	t := Trace{Source: src, Line: fenceLine}
	lp := &langParser{lang: traceLang, base: fenceLine}
	lp.fence(info, raw)
	items := lp.parse(src)
	t.Errors, t.Warnings = lp.errors, lp.warns
	p := &traceParser{t: &t}

	// Stage 1: lanes and steps.
	var lanes []string
	var raws []TraceNode
	for _, it := range items {
		switch it.Keyword {
		case "lane":
			switch {
			case utf8.RuneCountInString(it.Text) > maxLaneName:
				p.fail(rules.LaneNameInvalid, "", it.Line, "lane name %q is longer than %d characters", it.Text, maxLaneName)
			case slices.Contains(lanes, it.Text):
				p.fail(rules.LaneNameInvalid, "", it.Line, "lane %s is opened twice; put all its steps under one lane line", it.Text)
			}
			lanes = append(lanes, it.Text)
			p.laneLine = append(p.laneLine, it.Line)
		case "step":
			if it.Section == "" {
				p.fail(rules.StepBeforeLane, it.Name, it.Line, "the step comes before any lane; start the block with lane business (the most abstract level)")
				continue
			}
			n := TraceNode{ID: it.Name, Lane: it.Section, Text: it.Text, Line: it.Line,
				Ref: it.one("ref"), Why: it.one("why"), Change: it.one("change"), said: it.said()}
			for _, a := range it.all("next") {
				n.Next = p.edge(n.Next, "next", n.ID, a)
			}
			for _, a := range it.all("back") {
				n.Back = p.edge(n.Back, "back", n.ID, a)
			}
			n.Realizes = p.ids(it, "realizes")
			for _, g := range p.ids(it, "guards") {
				if _, ok := ParseInvRef(g); !ok {
					p.fail(rules.ReferenceWithSpaces, n.ID, it.Line, "guards names an invariant by id (I1), as parent#<id> or as <domain>#<id> (library#L1), not %q", g)
					continue
				}
				n.Guards = append(n.Guards, g)
			}
			p.contracts(&n, it)
			p.stepWarnings(&n, it)
			raws = append(raws, n)
		}
	}
	if len(raws) == 0 && len(t.Errors) == 0 {
		p.fail(rules.NoSteps, "", fenceLine, "the block has no steps; write lane business, then step B1: <what happens> under it")
	}
	if len(raws) > MaxTraceNodes {
		p.fail(rules.TooManySteps, "", fenceLine, "%d steps; a block has at most %d, so split it under several headings", len(raws), MaxTraceNodes)
	}
	if len(lanes) > 0 && (len(lanes) < MinTraceLanes || len(lanes) > MaxTraceLanes) {
		p.fail(rules.TooManyLanes, "", p.laneLine[0], "%d lanes; a trace has %d to %d, most abstract first", len(lanes), MinTraceLanes, MaxTraceLanes)
	}
	if len(t.Errors) > 0 {
		return t
	}

	// Stage 2: ids.
	laneOf := map[string]int{}
	for i, l := range lanes {
		laneOf[l] = i
	}
	byID := map[string]*TraceNode{}
	for i := range raws {
		n := &raws[i]
		if byID[n.ID] != nil {
			p.fail(rules.NameUsedTwice, n.ID, n.Line, "the id is used twice (first at line %d); give this step a new id", byID[n.ID].Line)
			continue
		}
		byID[n.ID] = n
	}
	if len(t.Errors) > 0 {
		return t
	}

	// Stage 3: what the edges name.
	for i := range raws {
		n := &raws[i]
		for _, e := range n.Next {
			m := byID[e.To]
			switch {
			case m == nil:
				p.fail(rules.UnknownStep, n.ID, n.Line, "next names %s, which is not a step of this block%s", e.To, CaseHint(e.To, "", maps.Keys(byID)))
			case m.Lane != n.Lane:
				p.fail(rules.EdgeAcrossLanes, n.ID, n.Line, "next names %s in lane %s; next stays within one lane, use realizes across lanes", e.To, m.Lane)
			case m.ID == n.ID:
				p.fail(rules.NextToItself, n.ID, n.Line, "next names the step itself; a step that repeats goes under back")
			}
		}
		for _, e := range n.Back {
			m := byID[e.To]
			switch {
			case m == nil:
				p.fail(rules.UnknownStep, n.ID, n.Line, "back names %s, which is not a step of this block%s", e.To, CaseHint(e.To, "", maps.Keys(byID)))
			case m.Lane != n.Lane:
				p.fail(rules.EdgeAcrossLanes, n.ID, n.Line, "back names %s in lane %s; back stays within one lane", e.To, m.Lane)
			}
		}
		var steps []string
		for _, r := range n.Realizes {
			m := byID[r]
			if m == nil {
				// A goal: named by a step of the first lane only.
				if ref, ok := ParseInvRef(r); ok && (ref.Domain == "" || ref.IsParent()) && laneOf[n.Lane] == 0 {
					n.Goals = append(n.Goals, r)
					continue
				}
			}
			steps = append(steps, r)
			switch {
			case m == nil && (goals[r] || strings.HasPrefix(r, ParentRef+"#")):
				p.fail(rules.RealizesNotAbove, n.ID, n.Line, "realizes %s, a goal; only a step of the first lane realizes a goal. Name the step above that this one implements%s", r, claimant(raws, r))
			case m == nil:
				p.fail(rules.UnknownStep, n.ID, n.Line, "realizes %s, which is neither a step of this block nor a goal%s", r, CaseHint(r, "", maps.Keys(byID)))
			case laneOf[m.Lane] >= laneOf[n.Lane]:
				p.fail(rules.RealizesNotAbove, n.ID, n.Line, "realizes %s in lane %s, which is not above %s; realizes names steps of more abstract lanes", r, m.Lane, n.Lane)
			}
		}
		n.Realizes = steps
	}
	if len(t.Errors) > 0 {
		return t
	}
	t.Lanes, t.Nodes = lanes, raws

	// Stage 4: order. next has no cycles; back returns to an earlier step.
	for _, c := range nextCycles(&t) {
		n := byID[c[len(c)-1]]
		p.fail(rules.NextCycle, n.ID, n.Line, "next edges form a cycle through %s; write the edge that returns as back", strings.Join(c, ", "))
	}
	if len(t.Errors) == 0 {
		reach := reachability(&t)
		for i := range raws {
			n := &raws[i]
			for _, e := range n.Back {
				if e.To != n.ID && !reach[e.To][n.ID] {
					p.fail(rules.BackGoesForward, n.ID, n.Line, "back names %s, which does not come before %s; a forward edge is a next", e.To, n.ID)
				}
			}
		}
	}
	if len(t.Errors) > 0 {
		t.Lanes, t.Nodes = nil, nil
		return t
	}
	p.graphWarnings()
	p.conditionNotes()
	t.Conditions = p.conds
	t.Assumes = assumptions(&t)
	return t
}

// traceParser holds what one block's validation has found.
type traceParser struct {
	t        *Trace
	laneLine []int // file lines of the lane headers
	conds    []Condition
}

func (p *traceParser) fail(rule, node string, line int, format string, a ...any) {
	p.t.Errors = append(p.t.Errors, newTraceError(rule, node, line, fmt.Sprintf(format, a...)))
}

func (p *traceParser) warn(rule, node string, line int, format string, a ...any) {
	p.t.Warnings = append(p.t.Warnings, newTraceError(rule, node, line, fmt.Sprintf(format, a...)))
}

func (p *traceParser) note(rule, node string, line int, format string, a ...any) {
	p.t.Notes = append(p.t.Notes, newTraceError(rule, node, line, fmt.Sprintf(format, a...)))
}

// edge adds a next or back edge; one named twice counts once (reference-repeated).
func (p *traceParser) edge(es []TraceEdge, kw, node string, a langAttr) []TraceEdge {
	if slices.ContainsFunc(es, func(o TraceEdge) bool { return o.To == a.Value }) {
		p.warn(rules.ReferenceRepeated, node, a.Line, "%s names %s twice", kw, a.Value)
		return es
	}
	return append(es, TraceEdge{To: a.Value, Label: a.Label})
}

// ids are the values of a repeated reference keyword, each once
// (reference-repeated).
func (p *traceParser) ids(it langItem, kw string) []string {
	var out []string
	for _, a := range it.all(kw) {
		if slices.Contains(out, a.Value) {
			p.warn(rules.ReferenceRepeated, it.Name, a.Line, "%s names %s twice", kw, a.Value)
			continue
		}
		out = append(out, a.Value)
	}
	return out
}

// stepWarnings are the warnings that need only one step (text-too-long,
// next-unlabelled, ref-invalid, back-unlabelled).
func (p *traceParser) stepWarnings(n *TraceNode, it langItem) {
	if utf8.RuneCountInString(n.Text) > advisedText {
		p.warn(rules.TextTooLong, n.ID, n.Line, "the text has %d characters; keep it under %d and put the rest in why or the prose", utf8.RuneCountInString(n.Text), advisedText)
	}
	if utf8.RuneCountInString(n.Why) > advisedWhy {
		p.warn(rules.TextTooLong, n.ID, n.Line, "why has %d characters; keep it under %d and put the rest in the prose", utf8.RuneCountInString(n.Why), advisedWhy)
	}
	for _, e := range append(slices.Clone(n.Next), n.Back...) {
		if utf8.RuneCountInString(e.Label) > advisedLabel {
			p.warn(rules.TextTooLong, n.ID, n.Line, "the label of the edge to %s has %d characters; keep it under %d", e.To, utf8.RuneCountInString(e.Label), advisedLabel)
		}
	}
	if n.Ref != "" && !refFormRe.MatchString(n.Ref) {
		p.warn(rules.RefInvalid, n.ID, n.Line, "ref %q is not of the form scheme:payload without spaces, such as gh:src/file.go#L10-L20", n.Ref)
	}
	if labelled := countLabels(n.Next); len(n.Next) > 1 && labelled > 0 && labelled < len(n.Next) {
		p.warn(rules.NextUnlabelled, n.ID, n.Line, "only some of the next edges have a label; say when each one is taken")
	}
	for _, e := range n.Back {
		if e.Label == "" {
			line := n.Line
			if l, ok := it.lines("back")[e.To]; ok {
				line = l
			}
			p.warn(rules.BackUnlabelled, n.ID, line, "back %s has no label; say when the flow stops returning, e.g. back %s: up to 3 times", e.To, e.To)
		}
	}
}

// nearest is the known keyword within two edits of k, if any.
func nearest(k string, known []string) string {
	best, dist := "", 3
	for _, c := range known {
		if d := editDistance(strings.ToLower(k), c); d < dist {
			best, dist = c, d
		}
	}
	return best
}

// Similar are the names that s most likely means, the nearest first and at
// most three: those a few letters away, then those that have s as a word.
func Similar(s string, names []string) []string {
	s = strings.ToLower(s)
	far := func(n string) int {
		if d := editDistance(s, n); d <= max(2, len(s)/4) {
			return d
		}
		if slices.Contains(strings.Split(n, "-"), s) {
			return len(s) + len(n)
		}
		return -1
	}
	var out []string
	for _, n := range names {
		if far(n) >= 0 {
			out = append(out, n)
		}
	}
	slices.SortStableFunc(out, func(a, b string) int { return far(a) - far(b) })
	return out[:min(3, len(out))]
}

func editDistance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			sub := 1
			if a[i-1] == b[j-1] {
				sub = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+sub)
		}
		prev = cur
	}
	return prev[len(b)]
}

func countLabels(es []TraceEdge) int {
	n := 0
	for _, e := range es {
		if e.Label != "" {
			n++
		}
	}
	return n
}

// Where names the trace in messages: its number, and the heading above it.
func (t *Trace) Where() string {
	s := fmt.Sprintf("trace %d", t.Index+1)
	if t.Title != "" {
		s += " (" + t.Title + ")"
	}
	return s
}
