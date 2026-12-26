package check

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/rules"
)

// The plan graph (spec 6.18): a document names its parent plan node with
// kalka_parent; goals are claimed by the goals and trace steps that
// realize them, and their states are computed, never written.

// Searcher is a Docs that may hold only the files checked: Searched is
// false then, and a plan node not found was not given rather than missing.
type Searcher interface{ Searched() bool }

// Docs finds documents of the plan graph by kalka_id.
type Docs interface {
	// ByID is the document with this kalka_id, nil when none is here.
	ByID(id string) *bp.Document
	// Children are the documents whose kalka_parent is id.
	Children(id string) []*bp.Document
}

// Filer is a Docs that says where a child was read, "" when it does not
// know. A document with no kalka_id is told from another by its file.
type Filer interface{ File(d *bp.Document) string }

// docKey is d's kalka_id, or file:<path> for a document without one, or
// nothing when its file is not known either.
func docKey(d *bp.Document, docs Docs) string {
	if id := d.KalkaID(); id != "" {
		return id
	}
	if f, ok := docs.(Filer); ok {
		if file := f.File(d); file != "" {
			return "file:" + file
		}
	}
	return ""
}

// States of goals (spec 6.18). They say what is written, never whether
// anything is done: kalka does not track implementation.
const (
	GoalUnclaimed = "unclaimed" // nothing realizes it
	GoalClaimed   = "claimed"   // a goal or a trace step realizes it
)

// PlanPath is the chain of plan nodes from the root to doc's parent, root
// first. Cycle is set when kalka_parent leads back; Missing is the id of
// the first parent not here.
func PlanPath(doc *bp.Document, docs Docs) (path []*bp.Document, missing string, cycle bool) {
	defer func() { slices.Reverse(path) }()
	seen := map[string]bool{strings.ToLower(doc.KalkaID()): true}
	for cur := doc; ; {
		id := cur.PlanParent()
		if id == "" {
			return path, "", false
		}
		if seen[strings.ToLower(id)] {
			return path, "", true
		}
		seen[strings.ToLower(id)] = true
		var p *bp.Document
		if docs != nil {
			p = docs.ByID(id)
		}
		if p == nil {
			return path, id, false
		}
		path = append(path, p)
		cur = p
	}
}

// GoalNode is a goal in the goal tree, with what realizes it, or a trace
// step that realizes one (Kind says which).
type GoalNode struct {
	Kind  string `json:"kind"`
	ID    string `json:"id"`
	Text  string `json:"text"`
	State string `json:"state,omitempty"`
	// Doc is the kalka_id of the document that holds it, file:<path> for a
	// child without one, Title its title,
	// Issue its kalka_issue; Own is set for the document viewed.
	Doc   string `json:"doc,omitempty"`
	Title string `json:"title,omitempty"`
	Issue string `json:"issue,omitempty"`
	Own   bool   `json:"own,omitempty"`
	// Section is the heading above its block: an own item's comment
	// anchor is §<section>#<id>. Trace is a step's block.
	Section string `json:"section,omitempty"`
	Trace   int    `json:"trace,omitempty"`
	Line    int    `json:"line,omitempty"`
	// Realizes are the goals a goal names.
	Realizes  []string   `json:"realizes,omitempty"`
	Claimants []GoalNode `json:"claimants,omitempty"`
	// Repeat is set where a goal comes again: its claimants are listed only
	// where the tree has it first.
	Repeat bool `json:"repeat,omitempty"`
}

// Kinds of goal tree nodes.
const (
	NodeGoal = "goal"
	NodeStep = "step"
)

// GoalTree is doc's goals that serve no other goal of the document, each
// with what realizes it, recursively: its own goals and trace steps, and
// the goals and steps of the documents below whose parent#<id> resolves
// to it (spec 6.18). A goal that serves several is under each, and lists
// its claimants the first time only (Repeat). States are computed; a goal nothing read
// claims has none while a trace that could realize it has an error.
func GoalTree(doc *bp.Document, docs Docs) []GoalNode {
	out := goalTree(doc, docs)
	if len(brokenTraces(doc, docs)) > 0 {
		var hold func(ns []GoalNode)
		hold = func(ns []GoalNode) {
			for i := range ns {
				if ns[i].State == GoalUnclaimed {
					ns[i].State = ""
				}
				hold(ns[i].Claimants)
			}
		}
		hold(out)
	}
	return out
}

// goalTree is GoalTree with every state as read.
func goalTree(doc *bp.Document, docs Docs) []GoalNode {
	out := []GoalNode{}
	w := &goalWalk{docs: docs, seen: map[string]bool{}, shown: map[string]string{}}
	for _, g := range doc.Goals() {
		if !realizesOwn(doc, g) {
			out = append(out, w.node(doc, g, true))
		}
	}
	return out
}

// realizesOwn reports whether a goal serves a goal of its own document,
// so that it is drawn under that goal.
func realizesOwn(doc *bp.Document, g bp.Goal) bool {
	for _, r := range g.Realizes {
		if ref, ok := bp.ParseInvRef(r); ok && ref.Domain == "" && ref.ID != g.ID && doc.Goal(ref.ID) != nil {
			return true
		}
	}
	return false
}

func nodeOf(doc *bp.Document, docs Docs, own bool) GoalNode {
	n := GoalNode{Doc: docKey(doc, docs), Title: doc.Title(), Own: own}
	if r, ok := doc.Issue(); ok {
		n.Issue = r.String()
	}
	return n
}

// goalWalk builds one goal tree. seen holds the goals on the way down (doc
// id and goal id), so goals that realize each other (goal-cycle) end; shown holds
// the state of each goal already in the tree with its claimants.
type goalWalk struct {
	docs  Docs
	seen  map[string]bool
	shown map[string]string
}

// node is g with its claimants, or a repeat of it.
func (w *goalWalk) node(doc *bp.Document, g bp.Goal, own bool) GoalNode {
	docs, seen := w.docs, w.seen
	n := nodeOf(doc, docs, own)
	n.Kind, n.ID, n.Text, n.Section, n.Line, n.Realizes = NodeGoal, g.ID, g.Text, g.Section, g.Line, g.Realizes
	key := docKey(doc, docs) + "#" + g.ID
	if state, ok := w.shown[key]; ok {
		n.State, n.Repeat = state, true
		return n
	}
	seen[key] = true
	defer delete(seen, key)
	claims := func(d *bp.Document, ref string, own bool) {
		for _, c := range d.GoalClaims() {
			if c.Ref != ref {
				continue
			}
			if c.Step {
				s := nodeOf(d, docs, own)
				s.Kind, s.ID, s.Text, s.Section, s.Trace, s.Line = NodeStep, c.ID, c.Text, c.Section, c.Trace, c.Line
				n.Claimants = append(n.Claimants, s)
				continue
			}
			if cg := d.Goal(c.ID); cg != nil && !seen[docKey(d, docs)+"#"+cg.ID] {
				n.Claimants = append(n.Claimants, w.node(d, *cg, own))
			}
		}
	}
	claims(doc, g.ID, own)
	if docs != nil && doc.KalkaID() != "" {
		// The documents below whose parent#<id> resolves here: no plan
		// node between them and doc has a goal of that id.
		var walk func(id string)
		walk = func(id string) {
			for _, ch := range children(docs, id) {
				at := docKey(ch, docs)
				if seen[at] {
					continue
				}
				seen[at] = true
				claims(ch, bp.ParentRef+"#"+g.ID, false)
				if ch.Goal(g.ID) == nil && ch.KalkaID() != "" {
					walk(ch.KalkaID())
				}
				delete(seen, at)
			}
		}
		walk(doc.KalkaID())
	}
	n.State = GoalClaimed
	if len(n.Claimants) == 0 {
		n.State = GoalUnclaimed
	}
	w.shown[key] = n.State
	return n
}

// ownGoals are the nodes of doc's own goals in a tree, at any depth, each
// once.
func ownGoals(ns []GoalNode) []GoalNode {
	var out []GoalNode
	for _, n := range ns {
		if n.Kind == NodeGoal && n.Own && !n.Repeat {
			out = append(out, n)
			out = append(out, ownGoals(n.Claimants)...)
		}
	}
	return out
}

// children are a document's children in a stable order: by title, then id.
func children(docs Docs, id string) []*bp.Document {
	cs := slices.Clone(docs.Children(id))
	slices.SortStableFunc(cs, func(a, b *bp.Document) int {
		if c := strings.Compare(a.Title(), b.Title()); c != 0 {
			return c
		}
		return strings.Compare(a.KalkaID(), b.KalkaID())
	})
	return cs
}

// planProblems are the plan-graph rules of doc (its parents and goals, and
// unknown-invariant
// for parent#<id> invariants).
func planProblems(doc *bp.Document, c DomainContext, docs Docs) []bp.Problem {
	var out []bp.Problem
	fm := doc.Frontmatter()
	parentLine := fm.KeyLine(bp.KeyParent)
	path, missing, cycle := PlanPath(doc, docs)
	hasParent := doc.PlanParent() != ""
	// searched: plan nodes were looked up beyond the files checked, so one
	// not found is missing (parent-not-found) rather than not given
	// (plans-not-here).
	searched := docs != nil
	if s, ok := docs.(Searcher); ok && !s.Searched() {
		searched = false
	}
	// unread is what else a plan node not here leaves out.
	unread := ""
	if len(doc.DomainRefs()) > 0 {
		unread = "; the references to domain invariants were not checked, as the domains are the epic's"
	}
	switch {
	case !hasParent:
	case cycle:
		out = append(out, bp.NewProblem(rules.ParentCycle, parentLine, cycleMessage(doc, path)))
	case missing != "" && !searched:
		out = append(out, bp.NewProblem(rules.PlansNotHere, parentLine, "the plan nodes above were not looked up, only the files checked, so the rules that need them were not run; check with --domain <folder>"+unread))
	case missing != "" && len(path) == 0:
		out = append(out, bp.NewProblem(rules.ParentNotFound, parentLine, fmt.Sprintf("kalka_parent names %s, which is not here; check the document together with its parent, or fix the id%s", missing, unread)))
	case missing != "":
		out = append(out, bp.NewProblem(rules.ParentNotFound, parentLine, fmt.Sprintf("%q, a plan node above, names its parent %s, which is not here; the invariants inherited from above it were not checked%s", path[0].Title(), missing, unread)))
	}
	var parent *bp.Document
	if len(path) > 0 && !cycle && path[len(path)-1].KalkaID() == doc.PlanParent() {
		parent = path[len(path)-1]
	}
	// parent#<id> with no parent (parent-reference-without-parent); a goal
	// parent#<id> names resolves to the nearest plan node above that has it
	// (unknown-goal when none does).
	usesParent := len(doc.ParentRefs()) > 0 || slices.ContainsFunc(doc.StopRefs(), func(a bp.InvUse) bool { return a.Ref.IsParent() })
	for _, c := range doc.GoalClaims() {
		ref, ok := bp.ParseInvRef(c.Ref)
		if !ok || !ref.IsParent() {
			continue
		}
		usesParent = true
		if parent == nil || missing != "" {
			continue
		}
		if GoalAbove(path, ref.ID) == nil {
			what := "goal"
			if c.Step {
				what = fmt.Sprintf("trace %d, step", c.Trace+1)
			}
			hint := ""
			for _, a := range slices.Backward(path) {
				if hint == "" {
					hint = bp.CaseHint(ref.ID, bp.ParentRef+"#", a.GoalIDs())
				}
			}
			p := bp.NewProblem(rules.UnknownGoal, c.Line, fmt.Sprintf("%s %s: realizes %s, and no plan node above, from %q up, has a goal %s%s", what, c.ID, c.Ref, parent.Title(), ref.ID, hint))
			p.Node = c.ID
			out = append(out, p)
		}
	}
	if usesParent && !hasParent {
		out = append(out, bp.NewProblem(rules.ParentReferenceWithoutParent, 1, "the document writes parent#<id> and has no kalka_parent; name the parent plan node with kalka_parent: <its kalka_id>"))
	}
	// Inherited invariants: parent#<id> resolves on the plan path; an own
	// invariant may not reuse an inherited id (inherited-item-redefined). One
	// of a domain is the domain's, whatever the plan nodes above call their
	// own: there one document of a plan tree says what becomes of an item
	// (inherited-item-redefined too).
	if !cycle && len(path) > 0 {
		inherited := map[string]*bp.Document{}
		for _, a := range slices.Backward(path) {
			for _, v := range a.Invariants() {
				if _, ok := inherited[v.ID]; !ok {
					inherited[v.ID] = a
				}
			}
		}
		for _, v := range doc.Invariants() {
			if a, ok := inherited[v.ID]; ok && v.For == "" {
				p := bp.NewProblem(rules.InheritedItemRedefined, v.Line, fmt.Sprintf("invariant %s: %q already has an invariant %s, which this document inherits and may not loosen or remove; name it as parent#%s, and give a new invariant a new id", v.ID, a.Title(), v.ID, v.ID))
				p.Node = v.ID
				out = append(out, p)
			}
		}
		out = append(out, changedTwice(doc, c, path)...)
		if parent != nil && missing == "" {
			for _, a := range doc.ParentRefs() {
				if _, ok := inherited[a.Ref.ID]; !ok {
					p := bp.NewProblem(rules.UnknownInvariant, a.Line, fmt.Sprintf("%s: %q and the plan nodes above it have no invariant %s%s", a.Text, parent.Title(), a.Ref.ID, bp.CaseHint(a.Ref.ID, bp.ParentRef+"#", maps.Keys(inherited))))
					p.Node = a.Text
					out = append(out, p)
				}
			}
		}
	}
	// Goal coverage. With only the files checked, the documents below were
	// not looked up: a root plan node with no trace says so (plans-not-here), and a
	// trace is still checked on its own.
	if !searched && doc.KalkaID() != "" && !goalsBelow(doc, docs) {
		if len(doc.Traces()) == 0 {
			if hasGoal(doc) && !hasParent {
				out = append(out, bp.NewProblem(rules.PlansNotHere, 1, "the plan nodes below were not looked up, only the files checked, so whether anything realizes the goals was not checked; check with --domain <folder>"))
			}
			return out
		}
	}
	// A goal nothing realizes is a warning only where something is meant
	// to: the document has documents below it, or a trace. A document with
	// neither is the acceptance level.
	below, traced := goalsBelow(doc, docs), len(doc.Traces()) > 0
	if !below && !traced {
		return out
	}
	broken := brokenTraces(doc, docs)
	var held []string
	first := 0
	for _, n := range ownGoals(goalTree(doc, docs)) {
		if n.State != GoalUnclaimed {
			continue
		}
		if len(broken) > 0 {
			// A step not read may realize it.
			held = append(held, n.ID)
			if first == 0 {
				first = n.Line
			}
			continue
		}
		var msg string
		switch {
		case below && traced:
			msg = fmt.Sprintf("goal %s: nothing realizes it yet; no goal of the documents below and no step of the trace names it", n.ID)
		case below:
			msg = fmt.Sprintf("goal %s: nothing realizes it yet; no goal of the documents below names it (realizes parent#%s)", n.ID, n.ID)
		default:
			msg = fmt.Sprintf("goal %s: no step of the trace realizes it; name it with realizes %s on the step of the first lane where it is reached", n.ID, n.ID)
		}
		p := bp.NewProblem(rules.GoalUnclaimed, n.Line, msg)
		p.Node = n.ID
		out = append(out, p)
	}
	// The document's own trace shows its error; one below is named here.
	var names []string
	for _, d := range broken {
		if d != doc {
			names = append(names, fmt.Sprintf("%q", d.Title()))
		}
	}
	if len(held) > 0 && len(names) > 0 {
		out = append(out, bp.NewProblem(rules.PlansNotHere, first, fmt.Sprintf("a trace of %s, below this document, has an error, so whether its steps realize %s was not checked; fix the trace there", strings.Join(names, " and of "), strings.Join(held, ", "))))
	}
	return out
}

// brokenTraces are doc and the documents below it that have a trace with
// an error: its steps are not known, and one may realize a goal of doc.
func brokenTraces(doc *bp.Document, docs Docs) []*bp.Document {
	var out []*bp.Document
	seen := map[string]bool{}
	var walk func(d *bp.Document)
	walk = func(d *bp.Document) {
		if d.HasBrokenTrace() {
			out = append(out, d)
		}
		if docs == nil || d.KalkaID() == "" || seen[d.KalkaID()] {
			return
		}
		seen[d.KalkaID()] = true
		for _, ch := range children(docs, d.KalkaID()) {
			if !seen[ch.KalkaID()] {
				walk(ch)
			}
		}
	}
	walk(doc)
	return out
}

func hasGoal(doc *bp.Document) bool { return len(doc.Goals()) > 0 }

func goalsBelow(doc *bp.Document, docs Docs) bool {
	return docs != nil && doc.KalkaID() != "" && len(docs.Children(doc.KalkaID())) > 0
}

// GoalsExpected reports whether something is meant to realize doc's goals:
// it has documents below it, or a trace (goal-unclaimed). A document with neither
// is the acceptance level.
func GoalsExpected(doc *bp.Document, docs Docs) bool {
	return goalsBelow(doc, docs) || len(doc.Traces()) > 0
}

// GoalAbove is the nearest plan node on path (root first) with a goal of
// this id: the one parent#<id> names. Nil when none has it.
func GoalAbove(path []*bp.Document, id string) *bp.Document {
	for _, a := range slices.Backward(path) {
		if a.Goal(id) != nil {
			return a
		}
	}
	return nil
}

// cycleMessage says where following kalka_parent loops: back to doc, or
// among the nodes above it.
func cycleMessage(doc *bp.Document, path []*bp.Document) string {
	if len(path) > 0 && path[0].PlanParent() != "" && !strings.EqualFold(path[0].PlanParent(), doc.KalkaID()) {
		for _, p := range path {
			if strings.EqualFold(p.KalkaID(), path[0].PlanParent()) {
				return fmt.Sprintf("following kalka_parent loops between %q and %q, above this document; the plan is a tree, so its root has no kalka_parent", path[0].Title(), p.Title())
			}
		}
	}
	return "following kalka_parent leads back to this document; the plan is a tree, so its root has no kalka_parent"
}

// domainItem is what a plan says of one item of a domain node, in a block
// for it.
type domainItem struct {
	key  string // the node, and the item's id or term as matched
	name string // the item as references write it
	id   string // its id or term
	node string // the node as the block names it
	what string // bp.ItemNew, bp.ItemChanged or itemRetired
	line int
	term bool
}

const itemRetired = "retired"

// domainItems are the items of doc's for blocks.
func domainItems(doc *bp.Document, c DomainContext) []domainItem {
	var out []domainItem
	add := func(node, id string, line int, term, retired, held bool) {
		team, name, ok := bp.ParseNode(node)
		if !ok {
			return
		}
		k := c.keyOf(team, name)
		if c.nodes[k] == nil {
			// A new child of a node on the path: in the plan's own team.
			if team == "" {
				team = doc.Team()
			}
			k = key(team, name)
		}
		it := domainItem{id: id, node: node, name: node + "#" + id, what: bp.ItemNew, line: line, term: term}
		it.key = k + "#" + id
		if term {
			it.key = k + "#term " + bp.PhraseKey(id)
		}
		switch {
		case retired:
			it.what = itemRetired
		case held:
			it.what = bp.ItemChanged
		}
		out = append(out, it)
	}
	for _, v := range doc.Invariants() {
		if v.For != "" {
			add(v.For, v.ID, v.Line, false, false, ItemKind(v, c) == bp.ItemChanged)
		}
	}
	for _, t := range doc.Glossary() {
		if t.For != "" {
			node, _ := c.LookupNode(t.For)
			add(t.For, t.Term, t.Line, true, false, nodeTerm(node, t.Term) != nil)
		}
	}
	for _, x := range doc.Retires() {
		add(x.For, x.Ref, x.Line, x.Block != bp.InvariantsInfo, true, true)
	}
	return out
}

// changedTwice are the items of domain nodes that doc and a plan node above
// it both add, change or retire: the domain's owner would get two answers
// for one item (inherited-item-redefined).
func changedTwice(doc *bp.Document, c DomainContext, path []*bp.Document) []bp.Problem {
	type above struct {
		doc *bp.Document
		domainItem
	}
	said := map[string]above{}
	for _, a := range slices.Backward(path) {
		for _, it := range domainItems(a, c) {
			if _, ok := said[it.key]; !ok {
				said[it.key] = above{a, it}
			}
		}
	}
	var out []bp.Problem
	for _, it := range domainItems(doc, c) {
		up, ok := said[it.key]
		if !ok {
			continue
		}
		kind, there := "invariant", ""
		if it.term {
			kind = "term"
		}
		switch {
		case up.what == itemRetired:
			there = fmt.Sprintf("already retires %s; say there what becomes of it", up.name)
		case up.what == bp.ItemNew && it.term:
			there = fmt.Sprintf("already adds %s to %s; change it there", up.id, up.node)
		case up.what == bp.ItemNew:
			there = fmt.Sprintf("already adds %s to %s; change it there, or guard it as parent#%s", up.id, up.node, up.id)
		case it.term:
			there = fmt.Sprintf("already changes %s; change it there", up.name)
		default:
			there = fmt.Sprintf("already changes %s; change it there, or guard it as %s", up.name, up.name)
		}
		p := bp.NewProblem(rules.InheritedItemRedefined, it.line, fmt.Sprintf("%s %s: %q, a plan node above, %s", kind, it.id, up.doc.Title(), there))
		p.Node = it.id
		out = append(out, p)
	}
	return out
}
