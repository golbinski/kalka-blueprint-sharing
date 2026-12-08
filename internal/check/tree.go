package check

import (
	"fmt"
	"slices"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

// The domain tree (spec 6.12): a domain node pins its parent's version
// with kalka_parent, so one pin names a whole path from the root. A
// document is read against the paths of the domain nodes it names.

// maxDepth bounds a path, so a cycle or a very deep tree cannot run away.
const maxDepth = 32

// DomainPath is the path from the root to one domain node, at the pinned
// versions: Nodes[0] is the root, the last the node itself. Missing names
// the first version on the way that is not available (Nodes then holds
// the part below it); Cycle is set when the pins lead back. Refs are the
// nodes' pins, team, name and version, beside Nodes: a path may cross
// teams (a domain team's root, a product team's subdomain below it).
type DomainPath struct {
	Ref     bp.DomainRef
	Nodes   []*bp.Document
	Refs    []bp.DomainRef
	Missing *bp.DomainRef
	Cycle   bool
}

// key names a node across teams.
func key(team, domain string) string { return team + "/" + domain }

// crossTeam reports a path whose nodes are of more than one team.
func (p DomainPath) crossTeam() bool {
	for _, r := range p.Refs {
		if r.Team != p.Ref.Team {
			return true
		}
	}
	return false
}

// Complete reports whether every version on the path is available.
func (p DomainPath) Complete() bool { return p.Missing == nil && !p.Cycle && len(p.Nodes) > 0 }

// Names are the domain names on the path, root first.
func (p DomainPath) Names() []string {
	var out []string
	for _, n := range p.Nodes {
		out = append(out, n.DomainName())
	}
	return out
}

// String shows the path with its versions, root first; with each node's
// team when the path crosses teams.
func (p DomainPath) String() string {
	var parts []string
	cross := p.crossTeam()
	for i, n := range p.Nodes {
		s := fmt.Sprintf("%s@v%d", n.DomainName(), n.DomainVersion())
		if cross {
			s = p.Refs[i].Team + "/" + s
		}
		parts = append(parts, s)
	}
	return strings.Join(parts, " › ")
}

// pathFrom follows the pins up from a domain node's document (the node at
// its version v).
func pathFrom(ref bp.DomainRef, node *bp.Document, ds Domains) DomainPath {
	p := DomainPath{Ref: ref}
	seen := map[string]bool{}
	cur, curRef := node, ref
	for cur != nil {
		if k := key(curRef.Team, curRef.Domain); seen[k] || len(p.Nodes) >= maxDepth {
			p.Cycle = true
			break
		} else {
			seen[k] = true
		}
		p.Nodes = append([]*bp.Document{cur}, p.Nodes...)
		p.Refs = append([]bp.DomainRef{curRef}, p.Refs...)
		up, ok := cur.DomainParent()
		if !ok {
			break
		}
		var next *bp.Document
		if ds != nil {
			next = ds.Version(up.Team, up.Domain, up.Version)
		}
		if next == nil {
			m := up
			p.Missing = &m
			break
		}
		cur, curRef = next, up
	}
	return p
}

// ResolvePath is the path of the node a reference names, or a path with
// Missing set to the reference itself when the node is not available.
func ResolvePath(ref bp.DomainRef, ds Domains) DomainPath {
	var node *bp.Document
	if ds != nil {
		node = ds.Version(ref.Team, ref.Domain, ref.Version)
	}
	if node == nil {
		m := ref
		return DomainPath{Ref: ref, Missing: &m}
	}
	return pathFrom(ref, node, ds)
}

// ownPath is a domain document's own path: its ancestors at the versions
// its pin names, and itself.
func ownPath(doc *bp.Document, ds Domains) DomainPath {
	ref := bp.DomainRef{Team: doc.Team(), Domain: doc.DomainName(), Version: doc.DomainVersion()}
	return pathFrom(ref, doc, ds)
}

// DomainContext is what a document is read against: the paths of the
// domain nodes it names (for a domain document, its own path), and every
// node on them by team and name. A node two paths hold at different
// versions is read at the newer (D021 says so).
type DomainContext struct {
	Paths []DomainPath
	// Plan are the plan nodes above a blueprint, root first: their own
	// words and invariants are on its knowledge path too.
	Plan  []*bp.Document
	nodes map[string]*bp.Document
	names map[string][]string // domain name → the keys of the nodes so named
}

// Nodes is how many domain nodes the paths hold.
func (c DomainContext) Nodes() int { return len(c.nodes) }

// Lookup is the node a reference names: by team and name, or by name
// alone when one node on the paths has it. Two nodes of one name in
// different teams make a bare name ambiguous: Lookup returns nil and
// their keys, so the reference can be written with its team (D022).
func (c DomainContext) Lookup(team, domain string) (*bp.Document, []string) {
	if team != "" {
		return c.nodes[key(team, domain)], nil
	}
	switch ks := c.names[domain]; len(ks) {
	case 0:
		return nil, nil
	case 1:
		return c.nodes[ks[0]], nil
	default:
		return nil, ks
	}
}

// keyOf is the key of the node Lookup finds, or "".
func (c DomainContext) keyOf(team, domain string) string {
	if team != "" {
		return key(team, domain)
	}
	if ks := c.names[domain]; len(ks) == 1 {
		return ks[0]
	}
	return ""
}

// ambiguous is D022's message: the reference written with each team.
func ambiguous(what string, keys []string, id string) string {
	var with []string
	for _, k := range keys {
		if id != "" {
			k += "#" + id
		}
		with = append(with, k)
	}
	return fmt.Sprintf("%s: nodes of several teams on the domain paths are named so; write it with its team: %s", what, strings.Join(with, " or "))
}

// LookupNode is Lookup of a node as for and references write it.
func (c DomainContext) LookupNode(s string) (*bp.Document, []string) {
	team, domain, ok := bp.ParseNode(s)
	if !ok {
		return nil, nil
	}
	return c.Lookup(team, domain)
}

func domainContext(doc *bp.Document, ds Domains, docs Docs) DomainContext {
	c := DomainContext{nodes: map[string]*bp.Document{}, names: map[string][]string{}}
	if doc.IsDomain() {
		if doc.DomainName() != "" {
			c.Paths = []DomainPath{ownPath(doc, ds)}
		}
	} else {
		for _, r := range scopeOf(doc, docs) {
			c.Paths = append(c.Paths, ResolvePath(r, ds))
		}
		c.Plan = planAncestors(doc, docs)
	}
	for _, p := range c.Paths {
		for i, n := range p.Nodes {
			k := key(p.Refs[i].Team, n.DomainName())
			old, ok := c.nodes[k]
			if !ok {
				c.names[n.DomainName()] = append(c.names[n.DomainName()], k)
				slices.Sort(c.names[n.DomainName()])
			}
			if !ok || n.DomainVersion() > old.DomainVersion() {
				c.nodes[k] = n
			}
		}
	}
	return c
}

// scopeOf are the domain pins a blueprint rests on (spec 6.18): a
// top-level blueprint's own, in kalka_parent; a story's are its root
// epic's, as released, followed up the plan tree. None when an epic
// above is not here or the parents lead back (P010, P012 say so).
func scopeOf(doc *bp.Document, docs Docs) []bp.DomainRef {
	seen := map[string]bool{}
	for d := doc; ; {
		up := d.PlanParent()
		if up == "" {
			return d.DomainRefsNamed()
		}
		if seen[up] || docs == nil || len(seen) > 64 {
			return nil
		}
		seen[up] = true
		if d = docs.ByID(up); d == nil {
			return nil
		}
	}
}

// planAncestors are the plan nodes above doc held here, root first; it
// stops where one is not here or the parents lead back.
func planAncestors(doc *bp.Document, docs Docs) []*bp.Document {
	if docs == nil {
		return nil
	}
	var out []*bp.Document
	seen := map[string]bool{}
	for d := doc; d.PlanParent() != "" && !seen[d.PlanParent()] && len(out) < 64; {
		seen[d.PlanParent()] = true
		if d = docs.ByID(d.PlanParent()); d == nil {
			break
		}
		out = append([]*bp.Document{d}, out...)
	}
	return out
}

// Complete reports whether every path is complete.
func (c DomainContext) Complete() bool {
	for _, p := range c.Paths {
		if !p.Complete() {
			return false
		}
	}
	return true
}

// Node is the pinned node of the first path, the document R003 and I040
// compare with newer versions.
func (c DomainContext) node(i int) *bp.Document {
	if i >= len(c.Paths) || len(c.Paths[i].Nodes) == 0 || c.Paths[i].Missing != nil && len(c.Paths[i].Nodes) == 0 {
		return nil
	}
	p := c.Paths[i]
	last := p.Nodes[len(p.Nodes)-1]
	if last.DomainName() != p.Ref.Domain {
		return nil
	}
	return last
}

// termsOf are a path's terms, root first, each with the node that defines
// it; a term an ancestor already defines (D010) keeps the ancestor's.
func termsOf(p DomainPath) []bp.Term {
	var out []bp.Term
	seen := map[string]bool{}
	for _, n := range p.Nodes {
		for _, t := range n.Glossary() {
			if seen[bp.PhraseKey(t.Term)] {
				continue
			}
			seen[bp.PhraseKey(t.Term)] = true
			t.Domain = n.DomainName()
			out = append(out, t)
		}
	}
	return refined(out, p.Nodes)
}

// refined fills each term's narrowings: the invariants of the nodes that
// name it with refines.
func refined(terms []bp.Term, nodes []*bp.Document) []bp.Term {
	for i := range terms {
		t := &terms[i]
		t.Refined = nil
		keys := map[string]bool{bp.PhraseKey(t.Term): true}
		for _, f := range t.Forms {
			keys[bp.PhraseKey(f)] = true
		}
		for _, n := range nodes {
			for _, v := range n.Invariants() {
				for _, r := range v.Refines {
					if keys[bp.PhraseKey(r)] {
						t.Refined = append(t.Refined, bp.Refinement{Domain: n.DomainName(), ID: v.ID, Statement: v.Statement})
					}
				}
			}
		}
	}
	return terms
}

// treeProblems are the domain-tree rules (D…) of a document.
func treeProblems(doc *bp.Document, c DomainContext, ds Domains) []bp.Problem {
	var out []bp.Problem
	fm := doc.Frontmatter()
	// A domain node's path starts at its parent pin; a blueprint's at the
	// domains its kalka_parent names, or its epic's.
	pin := fm.KeyLine(bp.KeyParent)
	for _, p := range c.Paths {
		switch {
		case p.Cycle:
			out = append(out, bp.NewProblem("D003", pin, fmt.Sprintf("the domain pins lead back to %s: %s; a domain tree has one root", p.Ref.Domain, p.String())))
		case p.Missing != nil && len(p.Nodes) > 0:
			out = append(out, bp.NewProblem("D002", pin, fmt.Sprintf("%s, on the path of %s to the root, is not kept here, so the rules that need it were not run", p.Missing, p.Ref)))
		}
	}
	if doc.IsDomain() {
		if len(c.Paths) == 1 {
			out = append(out, nodeProblems(doc, c.Paths[0], ds)...)
		}
		return out
	}
	out = append(out, diamond(doc, c)...)
	return out
}

// nodeProblems are the rules of one domain node against its ancestors and
// siblings: D010 to D012, D030, D031.
func nodeProblems(doc *bp.Document, p DomainPath, ds Domains) []bp.Problem {
	var out []bp.Problem
	name := doc.DomainName()
	var anc []*bp.Document
	if len(p.Nodes) > 1 && p.Nodes[len(p.Nodes)-1] == doc {
		anc = p.Nodes[:len(p.Nodes)-1]
	}
	// Words the ancestors define, with the node that defines each.
	defined := map[string]string{}
	var ancTerms []bp.Term
	for _, a := range anc {
		for _, t := range a.Glossary() {
			for _, ph := range append(append([]string{t.Term}, t.Forms...), t.Aliases...) {
				if _, ok := defined[bp.PhraseKey(ph)]; !ok {
					defined[bp.PhraseKey(ph)] = a.DomainName() + "#" + t.Term
				}
			}
			tt := t
			tt.Domain = a.DomainName()
			ancTerms = append(ancTerms, tt)
		}
	}
	for _, t := range doc.Glossary() {
		for _, ph := range append(append([]string{t.Term}, t.Forms...), t.Aliases...) {
			if where, ok := defined[bp.PhraseKey(ph)]; ok {
				pr := bp.NewProblem("D010", t.Line, fmt.Sprintf("glossary, %s: %q is already defined above, as %s; a subdomain only adds words: drop it here, use another word, or narrow the inherited one with an invariant that refines it", t.Term, ph, where))
				pr.Node = t.Term
				out = append(out, pr)
				break
			}
		}
	}
	// Terms on the path, for see, refines and D011.
	pathKeys := map[string]bool{}
	for _, t := range append(slices.Clone(ancTerms), doc.Glossary()...) {
		pathKeys[bp.PhraseKey(t.Term)] = true
		for _, f := range t.Forms {
			pathKeys[bp.PhraseKey(f)] = true
		}
	}
	if _, sub := doc.DomainParent(); sub && p.Complete() {
		for _, t := range doc.Glossary() {
			for _, s := range t.See {
				if !pathKeys[bp.PhraseKey(s)] {
					pr := bp.NewProblem("G016", t.Line, fmt.Sprintf("glossary, %s: see names %q, which is not a term of this glossary or of a domain above it", t.Term, s))
					pr.Node = t.Term
					out = append(out, pr)
				}
			}
		}
	}
	ancM, ownM := bp.NewMatcher(ancTerms), bp.NewMatcher(doc.Glossary())
	for _, v := range doc.Invariants() {
		for _, r := range v.Refines {
			if !pathKeys[bp.PhraseKey(r)] {
				pr := bp.NewProblem("D012", v.Line, fmt.Sprintf("invariant %s: refines %q, which is not a term on the path %s; name a term this domain inherits", v.ID, r, p.String()))
				pr.Node = v.ID
				out = append(out, pr)
			}
		}
		if len(anc) == 0 || len(v.Refines) > 0 {
			continue
		}
		inherited := ancM.Match(v.Statement)
		if len(inherited) > 0 && len(ownM.Match(v.Statement)) == 0 {
			var words []string
			for _, m := range inherited {
				w := ancTerms[m.Term].Term
				if !slices.Contains(words, w) {
					words = append(words, w)
				}
			}
			pr := bp.NewProblem("D011", v.Line, fmt.Sprintf("invariant %s speaks only of inherited terms (%s), so it narrows them; say which with refines %s", v.ID, strings.Join(words, ", "), words[0]))
			pr.Node = v.ID
			out = append(out, pr)
		}
	}
	// The parent is newer than the pin (D030).
	if up, ok := doc.DomainParent(); ok && ds != nil {
		if l := ds.Latest(up.Team, up.Domain); l > up.Version {
			out = append(out, bp.NewProblem("D030", doc.Frontmatter().KeyLine(bp.KeyParent), fmt.Sprintf("v%d of %s is available; this node extends v%d, and moves when its owner chooses", l, up.Domain, up.Version)))
		}
		// Siblings that define a term the same way (D031).
		if sib, ok := ds.(Siblings); ok {
			for _, s := range sib.Children(up.Team, up.Domain) {
				if s.DomainName() == name && s.Team() == doc.Team() {
					continue
				}
				for _, t := range doc.Glossary() {
					for _, o := range s.Glossary() {
						if bp.PhraseKey(t.Term) == bp.PhraseKey(o.Term) && bp.PhraseKey(t.Definition) == bp.PhraseKey(o.Definition) {
							pr := bp.NewProblem("D031", t.Line, fmt.Sprintf("glossary, %s: %s defines it the same way; lift it to %s, their common parent", t.Term, s.DomainName(), up.Domain))
							pr.Node = t.Term
							out = append(out, pr)
						}
					}
				}
			}
		}
	}
	return out
}

// Siblings is what D031 needs beyond Domains: the live documents of the
// domain nodes whose parent is the given domain.
type Siblings interface {
	Children(team, domain string) []*bp.Document
}

// diamond reports named domain nodes that pin different versions of a
// common ancestor (D021).
func diamond(doc *bp.Document, c DomainContext) []bp.Problem {
	var out []bp.Problem
	line := doc.Frontmatter().KeyLine(bp.KeyParent)
	for i := 0; i < len(c.Paths); i++ {
		for j := i + 1; j < len(c.Paths); j++ {
			a, b := c.Paths[i], c.Paths[j]
			for xi, x := range a.Nodes {
				for yi, y := range b.Nodes {
					if a.Refs[xi].Team == b.Refs[yi].Team && x.DomainName() == y.DomainName() && x.DomainVersion() != y.DomainVersion() {
						hi := max(x.DomainVersion(), y.DomainVersion())
						out = append(out, bp.NewProblem("D021", line, fmt.Sprintf("inconsistent ancestor versions of %s: %s, and %s; it is read at v%d", x.DomainName(), a.String(), b.String(), hi)))
					}
				}
			}
		}
	}
	return out
}

// qualifyProblems: when the named domain nodes define one word in two
// ways, an unqualified use is D020.
func qualifyProblems(doc *bp.Document, c DomainContext, g Glossary) []bp.Problem {
	if doc.IsDomain() || len(c.Paths) < 2 || g.State != GlossaryHeld {
		return nil
	}
	// Words with more than one meaning among the terms.
	meanings := map[string]map[string]string{} // phrase → definition → domain
	for _, t := range g.Terms {
		for _, ph := range append([]string{t.Term}, t.Forms...) {
			k := bp.PhraseKey(ph)
			if meanings[k] == nil {
				meanings[k] = map[string]string{}
			}
			meanings[k][bp.PhraseKey(t.Definition)] = t.Domain
		}
	}
	m := bp.NewMatcher(g.Terms)
	var out []bp.Problem
	for _, u := range doc.TermUses(m) {
		ds := meanings[bp.PhraseKey(u.Surface)]
		if len(ds) < 2 || u.Qualifier != "" {
			continue
		}
		var names []string
		for _, d := range ds {
			names = append(names, d+"#"+u.Surface)
		}
		slices.Sort(names)
		// Two versions of one domain differ (D021): not a word to qualify.
		if names = slices.Compact(names); len(names) < 2 {
			continue
		}
		p := bp.NewProblem("D020", u.Line, fmt.Sprintf("%q means different things in the named domains; write %s", u.Surface, strings.Join(names, " or ")))
		p.Node = u.Node
		if u.Column > 0 {
			p.Column, p.EndLine, p.EndColumn = u.Column, u.EndLine, u.EndColumn
		}
		out = append(out, p)
	}
	return out
}
