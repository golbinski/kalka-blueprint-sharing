package check

// What a blueprint does to its domains (docs/language.md): for blocks,
// changed items and retires, checked against the domain path; and the
// plan's own words, a leaf below the path.

import (
	"fmt"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

// termSlug is how retires names a term: lower case, dashes for spaces.
func termSlug(term string) string { return strings.ReplaceAll(bp.PhraseKey(term), " ", "-") }

// defined is where a word of the knowledge path is defined, and how.
type defined struct {
	where string // node#term, or the plan node's title
	term  bp.Term
}

// pathWords maps each word (term, form, alias) defined on the knowledge
// path to where: the domain paths when complete, then the plan nodes
// above.
func pathWords(c DomainContext) map[string]defined {
	out := map[string]defined{}
	put := func(where string, t bp.Term) {
		for _, ph := range append(append([]string{t.Term}, t.Forms...), t.Aliases...) {
			if _, ok := out[bp.PhraseKey(ph)]; !ok {
				out[bp.PhraseKey(ph)] = defined{where, t}
			}
		}
	}
	if c.Complete() {
		for _, p := range c.Paths {
			for _, n := range p.Nodes {
				for _, t := range n.Glossary() {
					put(n.DomainName()+"#"+t.Term, t)
				}
			}
		}
	}
	for _, d := range c.Plan {
		for _, t := range d.Glossary() {
			put(fmt.Sprintf("%q, a plan node above", d.Title()), t)
		}
	}
	return out
}

// forProblems are D010 for the plan's own words and D040 to D042, run
// when every node on the paths is here.
func forProblems(doc *bp.Document, c DomainContext) []bp.Problem {
	if doc.IsDomain() {
		return nil
	}
	var out []bp.Problem
	add := func(rule string, line int, node, format string, a ...any) {
		p := bp.NewProblem(rule, line, fmt.Sprintf(format, a...))
		p.Node = node
		out = append(out, p)
	}
	words := pathWords(c)
	for _, t := range doc.Glossary() {
		if t.For != "" {
			continue // a change of a path word, or a new one
		}
		for _, ph := range append(append([]string{t.Term}, t.Forms...), t.Aliases...) {
			w, ok := words[bp.PhraseKey(ph)]
			switch {
			case !ok:
				continue
			case bp.PhraseKey(t.Term) == bp.PhraseKey(w.term.Term) && bp.PhraseKey(t.Definition) == bp.PhraseKey(w.term.Definition):
				add("D013", t.Line, t.Term, "glossary, %s: %s defines it the same way; the entry here adds nothing and can go", t.Term, w.where)
			case strings.Contains(w.where, "#"):
				add("D010", t.Line, t.Term, "glossary, %s: %q is already defined on the domain path, as %s; the plan's own words only add: use that word, use another, or change it in a block for %s", t.Term, ph, w.where, strings.SplitN(w.where, "#", 2)[0])
			default:
				add("D010", t.Line, t.Term, "glossary, %s: %q is already defined by %s; a story only adds words to its epic's: use that word, or another", t.Term, ph, w.where)
			}
			break
		}
	}
	if len(c.Paths) == 0 || !c.Complete() {
		return out
	}
	for _, f := range doc.ForNodes() {
		team, name, _ := bp.ParseNode(f.Ref)
		n, amb := c.Lookup(team, name)
		if amb != nil {
			add("D022", f.Line, f.Ref, "%s", ambiguous("for "+f.Ref, amb, ""))
			continue
		}
		if n != nil {
			continue
		}
		if i := strings.LastIndex(name, "."); i > 0 {
			if up, _ := c.Lookup(team, name[:i]); up != nil {
				continue // a new child of a node on the path: founding it
			}
		}
		add("D040", f.Line, f.Ref, "for %s: no node of that name is on the domain path %s, nor is it a new child of one; add its domain to the top-level blueprint's kalka_parent", f.Ref, pathList(c))
	}
	for _, v := range doc.Invariants() {
		r, changed := v.Changes()
		if !changed {
			continue
		}
		ft, fn, _ := bp.ParseNode(v.For)
		n, _ := c.Lookup(r.Team, r.Domain)
		switch fnode, _ := c.Lookup(ft, fn); {
		case fn != r.Domain || (n != nil && fnode != nil && n != fnode):
			add("D041", v.Line, v.ID, "invariant %s changes an item of %s in a block for %s; write it in a block for %s", v.ID, r.Node(), v.For, r.Node())
		case n == nil || n.Invariant(r.ID) == nil:
			add("D041", v.Line, v.ID, "invariant %s changes %s, which %s does not have at the version on the path; give a new invariant its own id", v.ID, v.ID, r.Domain)
		}
	}
	for _, x := range doc.Retires() {
		r, ok := bp.ParseInvRef(x.Ref)
		n, amb := c.Lookup(r.Team, r.Domain)
		switch {
		case !ok || r.Domain == "" || r.IsParent():
			add("D042", x.Line, x.Ref, "retires %s: name a domain item as <domain>#<id>, or <domain>#<term> for a term", x.Ref)
		case amb != nil:
			add("D022", x.Line, x.Ref, "%s", ambiguous("retires "+x.Ref, amb, r.ID))
		case n == nil:
			add("D042", x.Line, x.Ref, "retires %s: %s is not on the domain path %s", x.Ref, r.Node(), pathList(c))
		case x.Block == bp.InvariantsInfo && n.Invariant(r.ID) == nil:
			add("D042", x.Line, x.Ref, "retires %s: %s has no invariant %s at the version on the path", x.Ref, r.Domain, r.ID)
		case x.Block == bp.GlossaryInfo && !hasTermSlug(n, r.ID):
			add("D042", x.Line, x.Ref, "retires %s: %s has no term %s at the version on the path", x.Ref, r.Domain, r.ID)
		}
	}
	return out
}

func hasTermSlug(n *bp.Document, slug string) bool {
	for _, t := range n.Glossary() {
		if termSlug(t.Term) == strings.ToLower(slug) {
			return true
		}
	}
	return false
}

func pathList(c DomainContext) string {
	var s []string
	for _, p := range c.Paths {
		s = append(s, p.String())
	}
	return strings.Join(s, "; ")
}

// Moves is what R004 needs beyond Domains: where a domain whose live
// document is gone moved, as its tombstone says (spec 20.7).
type Moves interface {
	// Moved is the team a domain of team moved to and the version its
	// first release there has, its source's last plus one.
	Moved(team, domain string) (to string, next int64, ok bool)
}

// movedProblems: a pin to a domain that moved is R004, with the new pin
// as its fix. The old versions keep resolving where they are kept.
func movedProblems(doc *bp.Document, ds Domains) []bp.Problem {
	mv, ok := ds.(Moves)
	if !ok {
		return nil
	}
	var pins []bp.DomainRef
	if doc.IsDomain() {
		if up, ok := doc.DomainParent(); ok {
			pins = append(pins, up)
		}
	} else {
		pins = doc.DomainRefsNamed()
	}
	var out []bp.Problem
	for _, r := range pins {
		to, next, ok := mv.Moved(r.Team, r.Domain)
		if !ok {
			continue
		}
		repin := bp.DomainRef{Team: to, Domain: r.Domain, Version: next}
		p := bp.NewProblem("R004", doc.Frontmatter().KeyLine(bp.KeyParent), fmt.Sprintf("%s moved to %s; repin to %s", r.Domain, to, repin))
		p.Fix = doc.ParentFix(r.String(), repin.String())
		out = append(out, p)
	}
	return out
}
