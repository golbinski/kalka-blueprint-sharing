package blueprint

import (
	"strings"
	"testing"
	"time"
)

const forPlan = "# Renewals\n\n## Plan\n\n```invariants v2\nfor library.loans\n\ninvariant N1: Online and desk renewals give the same due date\n  verified-by gh:test/renew_test.py#L10\ninvariant library.loans#L3: A loan is renewed at most three times\nretires library.loans#L5\n```\n\n```glossary v2\nfor library.loans\nterm renewal: Another loan period for a copy already lent\nterm loan: One copy lent for three weeks\n```\n"

const loansNode = "---\nkalka_kind: domain\nkalka_id: 7c1f0c2e8a7d4e3b9f510d2c4a6e8b13\nkalka_domain: library.loans\nkalka_team: lending\nkalka_owner: dana@example.org\nkalka_version: 4\n---\n# Loans\n\n```glossary v2\nterm loan: One copy lent\n```\n"

func TestProposalItemsAndBodies(t *testing.T) {
	bp, _ := Parse([]byte(forPlan))
	target, _ := Parse([]byte(loansNode))
	items := bp.ProposalItems("library.loans", target)
	var got []string
	for _, it := range items {
		got = append(got, it.Kind+" "+it.Name+" "+it.Case)
	}
	if strings.Join(got, "|") != "invariant N1 new|invariant library.loans#L3 change|term renewal new|term loan change|invariant library.loans#L5 retire" {
		t.Fatalf("items %q", got)
	}
	if items[1].Base != 4 || items[0].Base != 0 || items[0].Text != "invariant N1: Online and desk renewals give the same due date\n  verified-by gh:test/renew_test.py#L10" {
		t.Errorf("items %+v", items[:2])
	}
	p := Proposal{Target: "library.loans", SourceTeam: "lending", SourceID: "4be1c0ffee0100000000000000000000", SourceVersion: 3, SourcePlan: strings.Repeat("a", 64), Re: strings.Repeat("b", 32), Items: items}
	k := testKey("dana")
	e, err := NewProposal(target, "olga@example.org", time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), p, signerOf(k))
	if err != nil {
		t.Fatal(err)
	}
	back, ok := e.Proposal()
	if !ok || back.Body() != p.Body() || len(back.Items) != 5 || back.Items[0].Text != items[0].Text {
		t.Fatalf("round trip:\n%s\n%+v", e.Body, back)
	}
	direct := Proposal{Target: "library.loans", Direct: true, Items: items[:1]}
	if e, _ := NewProposal(target, "olga@example.org", time.Now(), direct, signerOf(k)); e == nil {
		t.Fatal("direct")
	} else if b, ok := e.Proposal(); !ok || !b.Direct {
		t.Fatalf("direct round trip %+v", b)
	}
	dec := Decision{Re: e.ID, On: 4, Items: []DecisionItem{{Name: "N1", Adopted: true, As: "L8"}, {Name: "library.loans#L5", Reason: "the desk still phones"}, {Name: "desk hold", Adopted: true, As: "desk hold"}, {Name: "night slip"}}}
	de, _ := NewDecision(target, "dana@example.org", time.Now(), dec, signerOf(k))
	if b, ok := de.Decision(); !ok || b.Body() != dec.Body() || b.Item("library.loans#L3").Adopted {
		t.Fatalf("decision %+v", b)
	}
	// Written by hand, both are refused.
	if _, err := Append(target, KindProposal, "olga@example.org", time.Now(), "", "", "", "x", signerOf(k)); err == nil {
		t.Error("a proposal by hand")
	}
}

// A decision counts when its author is the owner of the version it cites;
// the release that incorporates it stamps it; a proposal answered by a
// later one while open is superseded.
func TestProposalsOf(t *testing.T) {
	k := testKey("dana")
	d, _ := Parse([]byte(loansNode))
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	tick := func() time.Time { at = at.Add(time.Minute); return at }
	r4, _ := NewRelease(d, "dana@example.org", tick(), 4, false, nil, "", signerOf(k))
	d.AddEntry(r4)
	item := ProposalItem{Kind: ItemInvariant, Name: "N1", Case: CaseNew, Text: "invariant N1: a", Hash: ItemHash("invariant N1: a")}
	p1, _ := NewProposal(d, "olga@example.org", tick(), Proposal{Target: "library.loans", Direct: true, Items: []ProposalItem{item}}, signerOf(k))
	d.AddEntry(p1)
	p2, _ := NewProposal(d, "olga@example.org", tick(), Proposal{Target: "library.loans", Direct: true, Re: p1.ID, Items: []ProposalItem{item}}, signerOf(k))
	d.AddEntry(p2)
	forged, _ := NewDecision(d, "olga@example.org", tick(), Decision{Re: p2.ID, On: 4, Items: []DecisionItem{{Name: "N1", Adopted: true, As: "L8"}}}, signerOf(k))
	d.AddEntry(forged)
	dec, _ := NewDecision(d, "dana@example.org", tick(), Decision{Re: p2.ID, On: 4, Items: []DecisionItem{{Name: "N1", Adopted: true, As: "L8"}}}, signerOf(k))
	d.AddEntry(dec)
	ps := d.FileProposals()
	if len(ps) != 2 || ps[0].Superseded != p2.ID || ps[1].Decision == nil || ps[1].DecisionID != dec.ID || ps[1].Stamped != 0 || ps[1].Resolved() || ps[1].Outcome() != "accepted" {
		t.Fatalf("states %+v", ps)
	}
	r5, _ := NewRelease(d, "dana@example.org", tick(), 5, false, []string{dec.ID}, "", signerOf(k))
	d.AddEntry(r5)
	if ps = d.FileProposals(); ps[1].Stamped != 5 || !ps[1].Resolved() || ps[0].Open() {
		t.Fatalf("after the release %+v", ps)
	}
}
