package core

// Definition of done (spec 12.4): the views kalka check, invariants,
// context and graph print are the same on every member, whatever order
// the members' changes arrived in.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/check"
)

// views is what the four commands compute for the document id on n.
func (n *node) views(t *testing.T, id string) string {
	t.Helper()
	f, err := n.d.Store.Find(id)
	if err != nil || f == nil {
		t.Fatalf("%s holds no %s", n.email, id)
	}
	o := check.Options{Domains: storeDomains{n.d}, Docs: n.d.docsAt(f.Path)}
	r := check.Document(f.Doc, o)
	out, _ := json.Marshal(map[string]any{
		"check":      r.Problems,
		"invariants": check.Matrix(f.Doc, r.Context, n.d.docsAt(f.Path)),
		"context":    check.Context("doc.md", f.Doc, o, true),
		"graph":      check.BuildGraph("doc.md", f.Doc, check.GraphOptions{Options: o}),
	})
	return string(out)
}

func TestViewsAfterAnyMergeOrder(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example", "courier@parcels.example", "desk@parcels.example")
	a, b, c := ns[0], ns[1], ns[2]
	team := filepath.Base(a.d.teamDirs()[0].Dir)
	a.write(filepath.Join(team, "loans-domain.md"), loansDomainDoc)
	dpath := a.path(filepath.Join(team, "loans-domain.md"))
	waitStored(t, a, dpath, "ten loans")
	a.release(dpath, "")
	a.write("renewals.md", renewalPlan)
	waitStored(t, a, a.path("renewals.md"), "Online renewals")
	a.publish("renewals.md")
	plan := a.path("renewals.md")
	if _, err := a.d.Approve(plan, "", nil); err != nil {
		t.Fatal(err)
	}
	pid := must2(a.d.Store.Load(plan)).Doc.KalkaID()
	did := must2(a.d.Store.Load(dpath)).Doc.KalkaID()
	a.replicate(b)
	a.replicate(c)

	// Concurrent work: comments on both documents, and a direct proposal.
	for i, n := range []*node{a, b, c} {
		for _, id := range []string{pid, did} {
			p, _ := n.teamFile(id)
			if _, err := n.d.AddEntry(EntryRequest{Path: p, Kind: "comment", Body: n.email + " on " + id[:4] + strings.Repeat("!", i)}); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := c.d.Propose(must(c.teamFile(did)), "```invariants v2\ninvariant D1: A fine never exceeds the copy's price\n```\n"); err != nil {
		t.Fatal(err)
	}
	// Each member hears the others in another order.
	b.replicate(c)
	c.replicate(a)
	a.replicate(b)
	b.replicate(c)

	for _, id := range []string{pid, did} {
		raw := map[string]string{}
		for _, n := range ns {
			p, _ := n.teamFile(id)
			raw[n.email] = n.read(n.d.rel(p))
		}
		if raw[a.email] != raw[b.email] || raw[b.email] != raw[c.email] {
			t.Fatalf("%s differs between members:\n%s\n---\n%s", id, raw[a.email], raw[c.email])
		}
		if strings.Count(raw[a.email], "### comment") != 3 {
			t.Fatalf("comments missing:\n%s", raw[a.email])
		}
		va, vb, vc := a.views(t, id), b.views(t, id), c.views(t, id)
		if va != vb || vb != vc {
			t.Errorf("views of %s differ:\n%s\n---\n%s\n---\n%s", id, va, vb, vc)
		}
	}
	// The proposals read the same on every member.
	d := must2(b.d.Store.Load(must(b.teamFile(did)))).Doc
	if ps := d.FileProposals(); len(ps) != 2 || ps[1].Proposal.Direct != true {
		t.Fatalf("proposals %+v", ps)
	}
}
