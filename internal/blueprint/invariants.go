package blueprint

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/golbinski/kalka/internal/rules"
)

// InvariantsInfo is the first word of an invariants block's fence (spec
// 6.15).
const InvariantsInfo = "invariants"

// Limits of invariants (spec 6.15).
const (
	MaxInvariants    = 100
	advisedStatement = 300
)

// ParentRef is the reserved name of a reference to the parent plan node,
// parent#<id> (spec 6.18); it cannot be a domain name.
const ParentRef = "parent"

// invRefRe is a reference to an invariant or a goal: an id,
// parent#<id> or [<team>/]<domain>#<id>, the domain a dotted path.
var invRefRe = regexp.MustCompile(`^(?:(?:([a-z0-9][a-z0-9-]*)/)?([a-z0-9][a-z0-9-]*(?:\.[a-z0-9][a-z0-9-]*)*)#)?([A-Za-z][A-Za-z0-9_-]{0,31})$`)

// nodeRe is a domain node: [<team>/]<domain>.
var nodeRe = regexp.MustCompile(`^(?:([a-z0-9][a-z0-9-]*)/)?([a-z0-9][a-z0-9-]*(?:\.[a-z0-9][a-z0-9-]*)*)$`)

// ParseNode parses a domain node as for names it: library.loans, or
// platform/library.loans with its team.
func ParseNode(s string) (team, domain string, ok bool) {
	m := nodeRe.FindStringSubmatch(s)
	if m == nil || m[2] == ParentRef {
		return "", "", false
	}
	return m[1], m[2], true
}

// Invariant is one invariant of a document.
type Invariant struct {
	ID        string `json:"id"`
	Statement string `json:"statement"`
	Why       string `json:"why,omitempty"`
	// For is the domain node its block is for, "" for a plan-local
	// invariant. In a for block, a name the node has changes that item;
	// any other is new to the node.
	For string `json:"for,omitempty"`
	// Section is the slug of the heading above its block: its comment
	// anchor is §<section>#<id>.
	Section string `json:"section,omitempty"`
	Line    int    `json:"line"`
}

// What a blueprint's item is for the domain (docs/language.md): the
// node its block is for decides between new and changed.
const (
	ItemLocal   = "local"   // no for: the plan's own, ending with it
	ItemNew     = "new"     // in a for block, a name the node does not have
	ItemChanged = "changed" // in a for block, a name the node has
)

// ItemKind is what an item named name, in a block for node, does to the
// node's document target at the version on the path (nil when the node
// is new or not here): local, new or changed.
func ItemKind(forNode string, has bool) string {
	switch {
	case forNode == "":
		return ItemLocal
	case has:
		return ItemChanged
	}
	return ItemNew
}

// InvRef is a parsed reference: Domain is "" for the document's own,
// "parent" for the parent plan node's, or a domain name, with Team when
// the reference names it (spec 6.12: a path may span teams).
type InvRef struct {
	Team   string
	Domain string
	ID     string
}

// IsParent reports a parent#<id> reference.
func (r InvRef) IsParent() bool { return r.Domain == ParentRef }

func (r InvRef) String() string {
	if r.Domain == "" {
		return r.ID
	}
	return r.Node() + "#" + r.ID
}

// Node is the domain node the reference names, [<team>/]<domain>.
func (r InvRef) Node() string {
	if r.Team != "" {
		return r.Team + "/" + r.Domain
	}
	return r.Domain
}

// ParseInvRef parses `I3`, `parent#E1` or `library.reservations#R1`.
func ParseInvRef(s string) (InvRef, bool) {
	m := invRefRe.FindStringSubmatch(s)
	if m == nil {
		return InvRef{}, false
	}
	if m[1] != "" && m[2] == ParentRef {
		return InvRef{}, false
	}
	return InvRef{Team: m[1], Domain: m[2], ID: m[3]}, true
}

// InvUse is a reference to another document's invariant, in a trace
// step's guards.
type InvUse struct {
	Ref  InvRef `json:"-"`
	Text string `json:"ref"`
	Line int    `json:"line"`
	// Stop is the stop of a walkthrough that shows it, "" for a guards.
	Stop string `json:"-"`
}

// Invariants returns the invariants of the document's valid blocks, in
// order.
func (d *Document) Invariants() []Invariant { return d.invariants }

// Invariant returns the document's invariant with this id, or nil.
func (d *Document) Invariant(id string) *Invariant {
	for i := range d.invariants {
		if d.invariants[i].ID == id {
			return &d.invariants[i]
		}
	}
	return nil
}

// buildInvariants reads the invariants blocks and checks what needs no
// other document (spec 6.15): ids, guards of the document's own
// invariants, unguarded invariants.
func (d *Document) buildInvariants(fences []fence) {
	n := 0
	byID := map[string]int{} // id → file line of its first definition
	for _, f := range fences {
		if f.word != InvariantsInfo {
			continue
		}
		n++
		what := fmt.Sprintf("invariants %d", n)
		p := &langParser{lang: invariantsLang, base: f.line}
		invs := d.invariantBlock(p, f)
		section := ""
		if h := d.sectionHeading(f.line); h != nil {
			section = h.Slug
		}
		for _, v := range invs {
			if first, dup := byID[v.ID]; dup {
				p.twice(v.ID, v.Line, first)
				continue
			}
			byID[v.ID] = v.Line
			v.Section = section
			d.invariants = append(d.invariants, v)
		}
		d.blockProblems(what, "invariant ", p.errors, p.warns)
	}
	if len(d.invariants) > MaxInvariants {
		d.problem(rules.TooManyItems, 0, fmt.Sprintf("the document has %d invariants; at most %d are read", len(d.invariants), MaxInvariants))
		d.problems[len(d.problems)-1].Traits = rules.Invariants
		d.invariants = d.invariants[:MaxInvariants]
	}
	d.invariantChecks()
}

// invariantBlock reads one block's invariant lines.
func (d *Document) invariantBlock(p *langParser, f fence) []Invariant {
	p.fence(f.info, f.raw)
	items := p.parse(f.source)
	if len(items) == 0 && len(p.errors) == 0 {
		p.fail(rules.BlockEmpty, "", f.line, "the block is empty; write invariant I1: <what must hold>")
		return nil
	}
	var out []Invariant
	forNode, items := d.forDecls(p, items, InvariantsInfo, rules.ForInDomain)
	for _, it := range items {
		v := Invariant{ID: it.Name, Statement: it.Text, Line: it.Line, Why: it.one("why"), For: forNode}
		if utf8.RuneCountInString(v.Statement) > advisedStatement {
			p.warn(rules.TextTooLong, v.ID, it.Line, "the statement has %d characters; keep it under %d and put the rest in why", utf8.RuneCountInString(v.Statement), advisedStatement)
			p.warns[len(p.warns)-1].Traits = rules.Invariants
		}
		out = append(out, v)
	}
	return out
}

// invariantChecks are the checks of spec 6.15 that need no other document:
// guards naming the document's own invariants (unknown-invariant), and its
// own invariants no step guards where there is a trace (invariant-unguarded).
// A step the plan removes keeps nothing true once it is carried out. A trace
// with an error may hold the guard, so invariant-unguarded waits until it is
// read.
func (d *Document) invariantChecks() {
	for _, t := range d.traces {
		if !t.Valid() {
			continue
		}
		for _, n := range t.Nodes {
			for _, g := range n.Guards {
				r, _ := ParseInvRef(g)
				r = d.ownRef(r)
				if r.Domain == "" && d.Invariant(r.ID) == nil {
					p := NewProblem(rules.UnknownInvariant, n.Line, fmt.Sprintf("trace %d, node %s: guards %s, which is not an invariant of this document%s", t.Index+1, n.ID, g, CaseHint(r.ID, "", d.InvariantIDs())))
					p.Node = n.ID
					d.problems = append(d.problems, p)
				}
			}
		}
	}
	for _, v := range d.Unguarded() {
		by := "no trace step guards it"
		if gone := d.GuardedBy(v.ID); len(gone) == 1 {
			by = "only " + gone[0].Node + " guards it, and the plan removes that step"
		} else if len(gone) > 1 {
			by = "only " + guardNames(gone) + " guard it, and the plan removes those steps"
		}
		d.invProblem(rules.InvariantUnguarded, v, "%s; add guards %s to the steps that keep it true, or say in the text why none does", by, v.ID)
	}
}

// Unguarded are the document's own invariants that no live trace step
// guards; none where that is not known (TracesRead).
func (d *Document) Unguarded() []Invariant {
	if !d.TracesRead() {
		return nil
	}
	var out []Invariant
	for _, v := range d.invariants {
		if !slices.ContainsFunc(d.GuardedBy(v.ID), func(n TraceRefNode) bool { return !n.Removed }) {
			out = append(out, v)
		}
	}
	return out
}

// TracesRead reports whether the document has a trace and none has an
// error: only then does an item no step names say something.
func (d *Document) TracesRead() bool {
	return len(d.traces) > 0 && !d.HasBrokenTrace()
}

// HasBrokenTrace reports whether a trace has an error, so that its steps
// are not known.
func (d *Document) HasBrokenTrace() bool {
	return slices.ContainsFunc(d.traces, func(t Trace) bool { return !t.Valid() })
}

func (d *Document) invProblem(rule string, v Invariant, format string, a ...any) {
	p := NewProblem(rule, v.Line, "invariant "+v.ID+": "+fmt.Sprintf(format, a...))
	p.Node = v.ID
	d.problems = append(d.problems, p)
}

// DomainRefs are the references to domain invariants in trace guards,
// each once, with the line of its first use.
func (d *Document) DomainRefs() []InvUse {
	return d.invRefs(func(r InvRef) bool {
		return r.Domain != "" && !r.IsParent() && !(d.IsDomain() && r.Domain == d.DomainName() && (r.Team == "" || r.Team == d.Team()))
	})
}

// ParentRefs are the references to the invariants of plan nodes above,
// parent#<id>, in trace guards.
func (d *Document) ParentRefs() []InvUse {
	return d.invRefs(InvRef.IsParent)
}

func (d *Document) invRefs(keep func(InvRef) bool) []InvUse {
	var out []InvUse
	add := func(s string, line int) {
		r, ok := ParseInvRef(s)
		if !ok || !keep(r) {
			return
		}
		if !slices.ContainsFunc(out, func(a InvUse) bool { return a.Text == s }) {
			out = append(out, InvUse{Ref: r, Text: s, Line: line})
		}
	}
	for _, t := range d.traces {
		for _, n := range t.Nodes {
			for _, g := range n.Guards {
				add(g, n.Line)
			}
		}
	}
	return out
}

// HasInvariant reports whether slug#id names an invariant under that
// heading: a comment anchor (spec 6.15).
func (d *Document) HasInvariant(slug, id string) bool {
	v := d.Invariant(id)
	return v != nil && v.Section == slug
}

// ItemFor is the document's own invariant that a reference into a domain
// means here: the one a block for that node gives, library#L1 for L1 in a
// block for library. Nil when no block does.
func (d *Document) ItemFor(r InvRef) *Invariant {
	if r.Domain == "" || r.IsParent() {
		return nil
	}
	for i := range d.invariants {
		v := &d.invariants[i]
		team, name, ok := ParseNode(v.For)
		if ok && v.ID == r.ID && name == r.Domain && (team == "" || r.Team == "" || team == r.Team) {
			return v
		}
	}
	return nil
}

// ownRef is a reference to one of the document's own invariants by its id
// alone: a domain document may name itself, and a plan names what it says
// of a domain node by the node's name too. Any other is unchanged.
func (d *Document) ownRef(r InvRef) InvRef {
	if d.IsDomain() && r.Domain == d.DomainName() && (r.Team == "" || r.Team == d.Team()) || d.ItemFor(r) != nil {
		return InvRef{ID: r.ID}
	}
	return r
}

// GuardedBy are the trace steps, removed ones too, that guard an invariant
// reference, by any of the names it has in the document, as
// "trace index/node id".
func (d *Document) GuardedBy(ref string) []TraceRefNode {
	var out []TraceRefNode
	r, _ := ParseInvRef(ref)
	r = d.ownRef(r)
	for _, t := range d.traces {
		for _, n := range t.Nodes {
			for _, g := range n.Guards {
				if gr, _ := ParseInvRef(g); d.ownRef(gr) == r {
					out = append(out, TraceRefNode{Trace: t.Index, Node: n.ID, Section: t.Section, Removed: !n.Live()})
				}
			}
		}
	}
	return out
}

// TraceRefNode names one step of one trace block.
type TraceRefNode struct {
	Trace   int    `json:"trace"`
	Node    string `json:"node"`
	Section string `json:"section,omitempty"`
	// Removed is set for a step with change removed: it guards nothing once
	// the plan is carried out.
	Removed bool `json:"removed,omitempty"`
}

// guardNames lists steps by their ids, each once.
func guardNames(ns []TraceRefNode) string {
	var out []string
	for _, n := range ns {
		if !slices.Contains(out, n.Node) {
			out = append(out, n.Node)
		}
	}
	return strings.Join(out, ", ")
}
