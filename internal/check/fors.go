package check

// What a blueprint does to its domains (docs/language.md): for blocks,
// changed items and retires, checked against the domain path; and the
// plan's own words, a leaf below the path.

import (
	"fmt"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

// nodeName is a for or reference target without its team prefix.
func nodeName(s string) string {
	if _, after, ok := strings.Cut(s, "/"); ok {
		return after
	}
	return s
}

// termSlug is how retires names a term: lower case, dashes for spaces.
func termSlug(term string) string { return strings.ReplaceAll(bp.PhraseKey(term), " ", "-") }

// pathWords maps each word (term, form, alias) defined on the paths to
// node#term.
func pathWords(c DomainContext) map[string]string {
	out := map[string]string{}
	for _, p := range c.Paths {
		for _, n := range p.Nodes {
			for _, t := range n.Glossary() {
				for _, ph := range append(append([]string{t.Term}, t.Forms...), t.Aliases...) {
					if _, ok := out[bp.PhraseKey(ph)]; !ok {
						out[bp.PhraseKey(ph)] = n.DomainName() + "#" + t.Term
					}
				}
			}
		}
	}
	return out
}

// forProblems are D010 for the plan's own words and D040 to D042, run
// when every node on the paths is here.
func forProblems(doc *bp.Document, c DomainContext) []bp.Problem {
	if doc.IsDomain() || len(c.Paths) == 0 || !c.Complete() {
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
			if where, ok := words[bp.PhraseKey(ph)]; ok {
				add("D010", t.Line, t.Term, "glossary, %s: %q is already defined on the domain path, as %s; the plan's own words only add: use that word, use another, or change it in a block for %s", t.Term, ph, where, strings.SplitN(where, "#", 2)[0])
				break
			}
		}
	}
	for _, f := range doc.ForNodes() {
		name := nodeName(f.Ref)
		if c.ByName[name] != nil {
			continue
		}
		if i := strings.LastIndex(name, "."); i > 0 && c.ByName[name[:i]] != nil {
			continue // a new child of a node on the path: founding it
		}
		add("D040", f.Line, f.Ref, "for %s: no node of that name is on the domain path %s, nor is it a new child of one; add its domain to the top-level blueprint's kalka_parent", f.Ref, pathList(c))
	}
	for _, v := range doc.Invariants() {
		r, changed := v.Changes()
		if !changed {
			continue
		}
		switch n := c.ByName[r.Domain]; {
		case nodeName(v.For) != r.Domain:
			add("D041", v.Line, v.ID, "invariant %s changes an item of %s in a block for %s; write it in a block for %s", v.ID, r.Domain, v.For, r.Domain)
		case n == nil || n.Invariant(r.ID) == nil:
			add("D041", v.Line, v.ID, "invariant %s changes %s, which %s does not have at the version on the path; give a new invariant its own id", v.ID, v.ID, r.Domain)
		}
	}
	for _, x := range doc.Retires() {
		r, ok := bp.ParseInvRef(x.Ref)
		n := c.ByName[r.Domain]
		switch {
		case !ok || r.Domain == "" || r.IsParent():
			add("D042", x.Line, x.Ref, "retires %s: name a domain item as <domain>#<id>, or <domain>#<term> for a term", x.Ref)
		case n == nil:
			add("D042", x.Line, x.Ref, "retires %s: %s is not on the domain path %s", x.Ref, r.Domain, pathList(c))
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
