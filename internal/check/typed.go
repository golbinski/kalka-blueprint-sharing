package check

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/rules"
)

// States of a document's glossary (spec 6.16, 13).
const (
	GlossaryHeld    = "held"     // linked against Terms
	GlossaryNotKept = "not-kept" // the referenced version is not here
	GlossaryNone    = "none"     // no glossary: none of its own, no domain named
)

// Glossary is the glossary a document is linked against.
type Glossary struct {
	// Ref is the domain version, such as parcels/delivery@v3; for a domain
	// document its own name and version; "" for a blueprint's own.
	Ref   string    `json:"ref,omitempty"`
	State string    `json:"state"`
	Terms []bp.Term `json:"terms"`
	// Own: the terms are the document's own blocks, at its own lines.
	Own bool `json:"own,omitempty"`
}

// GlossaryOf is the glossary doc is linked against (spec 6.16): the
// terms on the paths of the domain nodes it names, at the pinned versions;
// for a domain document, its own path; for a blueprint that names no
// domain, its own blocks.
func GlossaryOf(doc *bp.Document, c DomainContext) Glossary {
	if !doc.IsDomain() && len(c.Paths) == 0 {
		g := Glossary{State: GlossaryNone, Terms: planTerms(append(slices.Clone(c.Plan), doc), map[string]bool{})}
		addRules(g.Terms, doc, c)
		if len(g.Terms) > 0 {
			g.State, g.Own = GlossaryHeld, true
		}
		return g.norm()
	}
	if doc.IsDomain() {
		g := Glossary{State: GlossaryNone, Own: true, Ref: bp.AtVersion(doc.DomainName(), doc.DomainVersion())}
		var terms []bp.Term
		if len(c.Paths) == 1 {
			terms = c.termsOf(c.Paths[0])
		} else {
			terms = slices.Clone(doc.Glossary())
		}
		addRules(terms, doc, c)
		g.Terms = terms
		if len(terms) > 0 {
			g.State = GlossaryHeld
		}
		return g.norm()
	}
	var refs []string
	for _, p := range c.Paths {
		refs = append(refs, p.Ref.String())
	}
	g := Glossary{Ref: strings.Join(refs, ", ")}
	if len(c.Paths) == 0 {
		return Glossary{State: GlossaryNone}.norm()
	}
	if !c.Complete() {
		g.State = GlossaryNotKept
		return g.norm()
	}
	g.State = GlossaryHeld
	seen := map[string]bool{}
	words := map[string]bool{}
	for _, p := range c.Paths {
		for _, t := range c.termsOf(p) {
			k := t.Domain + "#" + bp.PhraseKey(t.Term)
			if !seen[k] {
				seen[k] = true
				words[bp.PhraseKey(t.Term)] = true
				g.Terms = append(g.Terms, t)
			}
		}
	}
	// The plan's own words, and those of the plan nodes above it, are a
	// leaf below the path (spec 6.16): linked together with it, never
	// replacing a word the path defines.
	g.Terms = append(g.Terms, planTerms(append(slices.Clone(c.Plan), doc), words)...)
	addRules(g.Terms, doc, c)
	return g.norm()
}

// BlockTerms are the terms of the document's own glossary blocks as they
// are written, a change of a domain's word included, with the invariants
// that mention them: what the page draws in the blocks' place.
func BlockTerms(doc *bp.Document, c DomainContext) []bp.Term {
	terms := slices.Clone(doc.Glossary())
	addRules(terms, doc, c)
	return terms
}

func (g Glossary) norm() Glossary {
	if g.Terms == nil {
		g.Terms = []bp.Term{}
	}
	return g
}

// termProblems: every use of an alias is alias-used, with the term as a fix
// where the position is known.
func termProblems(doc *bp.Document, g Glossary) []bp.Problem {
	if g.State != GlossaryHeld || len(g.Terms) == 0 {
		return nil
	}
	m := bp.NewMatcher(g.Terms)
	var out []bp.Problem
	for _, u := range doc.TermUses(m) {
		if !u.Alias {
			continue
		}
		term := g.Terms[u.Term].Term
		where := ""
		switch u.Where {
		case "trace":
			where = "node " + u.Node + ": "
		case "invariant":
			where = "invariant " + u.Node + ": "
		case "goal":
			where = u.Node + ": "
		}
		in := "the " + g.Ref + " glossary"
		if g.Ref == "" {
			in = "this blueprint's glossary"
		}
		p := bp.NewProblem(rules.AliasUsed, u.Line, fmt.Sprintf("%s%q is an alias in %s; write %q", where, u.Surface, in, term))
		p.Node = u.Node
		if u.Column > 0 {
			p.Column, p.EndLine, p.EndColumn = u.Column, u.EndLine, u.EndColumn
			p.Fix = &bp.Fix{Text: matchCase(term, u.Surface), Line: u.Line, Column: u.Column, EndLine: u.EndLine, EndColumn: u.EndColumn}
		}
		out = append(out, p)
	}
	return out
}

// matchCase capitalizes the replacement's first letter when the text it
// replaces starts with a capital.
func matchCase(term, surface string) string {
	r, _ := utf8.DecodeRuneInString(surface)
	if !unicode.IsUpper(r) {
		return term
	}
	t, size := utf8.DecodeRuneInString(term)
	return string(unicode.ToUpper(t)) + term[size:]
}

// invariantProblems resolve references to domain invariants (spec 6.15):
// unknown-invariant for one that does not resolve (not judged in a story
// whose epic is not here: parent-not-found, plans-not-here or parent-cycle
// says so), invariant-gone-in-newer for one a newer held version of the
// pinned node no longer has. A version not held is domain-not-here, once,
// elsewhere.
func invariantProblems(doc *bp.Document, c DomainContext, ds Domains, refs []bp.InvUse) []bp.Problem {
	if len(refs) == 0 {
		return nil
	}
	var out []bp.Problem
	add := func(rule string, a bp.InvUse, format string, args ...any) {
		p := bp.NewProblem(rule, a.Line, a.Text+": "+fmt.Sprintf(format, args...))
		p.Node = a.Text
		if a.Stop != "" {
			p.Message, p.Node = "stop "+a.Stop+": shows "+p.Message, a.Stop
		}
		out = append(out, p)
	}
	var onPath []string
	for _, p := range c.Paths {
		for _, n := range p.Names() {
			if !slices.Contains(onPath, n) {
				onPath = append(onPath, n)
			}
		}
	}
	// newer versions of the pinned nodes, by team and name
	newer := map[string]*bp.Document{}
	if !doc.IsDomain() && ds != nil {
		for _, p := range c.Paths {
			if l := ds.Latest(p.Ref.Team, p.Ref.Domain); !p.Ref.Unversioned() && l > p.Ref.Version {
				if v := ds.Version(p.Ref.Team, p.Ref.Domain, l); v != nil {
					newer[key(p.Ref.Team, p.Ref.Domain)] = v
				}
			}
		}
	}
	for _, a := range refs {
		dom, amb := c.Lookup(a.Ref.Team, a.Ref.Domain)
		k := c.keyOf(a.Ref.Team, a.Ref.Domain)
		switch {
		case !doc.IsDomain() && c.top == nil:
		case c.top != nil && c.top != doc && len(c.Paths) == 0:
			add(rules.UnknownInvariant, a, "its epic %q rests on no domain version; add kalka_parent: <team>/%s@v<N> to the epic", c.top.Title(), a.Ref.Domain)
		case len(c.Paths) == 0:
			add(rules.UnknownInvariant, a, "the document rests on no domain version; add kalka_parent: <team>/%s@v<N>", a.Ref.Domain)
		case amb != nil:
			add(rules.DomainNeedsTeam, a, "%s", ambiguous(a.Text, amb, a.Ref.ID))
		case dom == nil && c.Complete():
			add(rules.UnknownInvariant, a, "%s is not on the path from the named domain to the root (%s); name an invariant of one of those domains", a.Ref.Node(), strings.Join(onPath, ", "))
		case dom == nil:
			// domain-not-here says a version is not here.
		case dom.Invariant(a.Ref.ID) == nil && doc.ItemFor(a.Ref) != nil:
			add(rules.UnknownInvariant, a, "%s has no invariant %s yet: it is new in this plan, so name it %s", bp.AtVersion(a.Ref.Node(), dom.DomainVersion()), a.Ref.ID, a.Ref.ID)
		case dom.Invariant(a.Ref.ID) == nil:
			add(rules.UnknownInvariant, a, "%s has no invariant %s%s", bp.AtVersion(a.Ref.Node(), dom.DomainVersion()), a.Ref.ID, bp.CaseHint(a.Ref.ID, a.Ref.Node()+"#", dom.InvariantIDs()))
		case newer[k] != nil && newer[k].Invariant(a.Ref.ID) == nil:
			n := newer[k]
			add(rules.InvariantGoneInNewer, a, "v%d of %s no longer has %s; the plan relies on something the domain no longer promises", n.DomainVersion(), k, a.Ref.ID)
		}
	}
	return out
}

// planTerms are the words of the plan nodes above doc, root first, then
// its own, each once and none that words already holds.
func planTerms(docs []*bp.Document, words map[string]bool) []bp.Term {
	var out []bp.Term
	for _, d := range docs {
		for _, t := range d.Glossary() {
			if k := bp.PhraseKey(t.Term); !words[k] {
				words[k] = true
				out = append(out, t)
			}
		}
	}
	return out
}

func fmValue(doc *bp.Document, key string) string {
	v, _ := doc.Frontmatter().Get(key)
	return v
}
