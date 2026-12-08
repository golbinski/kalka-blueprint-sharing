package core

// Adoption (spec 6.21), with two daemons of one team: the depot owns the
// loans domain, the courier writes a blueprint for it.

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

const loansDomainDoc = "---\nkalka_kind: domain\nkalka_domain: loans\n---\n# Loans\n\n" +
	"```glossary v2\nterm loan: One copy lent to one member\n```\n\n" +
	"```invariants v2\ninvariant L1: A member has at most ten loans\ninvariant L2: A loan is renewed at most twice\ninvariant L3: A copy is on one loan at a time\n```\n"

const renewalPlan = "---\nkalka_parent: parcels/loans@v1\n---\n# Online renewals\n\n## Plan\n\nRenew online.\n\n" +
	"```invariants v2\nfor loans\n\ninvariant N1: Online and desk renewals give the same due date\n  verified-by gh:test/renew_test.py#L10\ninvariant loans#L2: A loan is renewed at most three times\n  verified-by gh:test/renew_test.py#L20\nretires loans#L3\n```\n\n" +
	"```glossary v2\nfor loans\nterm renewal: Another loan period for a copy already lent\n```\n"

func TestAdoption(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example", "courier@parcels.example")
	depot, courier := ns[0], ns[1]
	team := filepath.Base(depot.d.teamDirs()[0].Dir)
	depot.write(filepath.Join(team, "loans-domain.md"), loansDomainDoc)
	dpath := depot.path(filepath.Join(team, "loans-domain.md"))
	waitStored(t, depot, dpath, "ten loans")
	depot.release(dpath, "")
	did := must2(depot.d.Store.Load(dpath)).Doc.KalkaID()
	depot.replicate(courier)

	courier.write("renewals.md", renewalPlan)
	waitStored(t, courier, courier.path("renewals.md"), "Online renewals")
	courier.publish("renewals.md")
	path := courier.path("renewals.md")
	r, err := courier.d.Approve(path, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Proposed) != 1 || r.Proposed[0].Proposal == "" || r.Proposed[0].Items != 4 || r.Proposed[0].Domain != "parcels/loans" {
		t.Fatalf("proposed %+v", r.Proposed)
	}
	first := r.Proposed[0].Proposal
	// Again: nothing new.
	if lines, err := courier.d.ProposeFrom(path); err != nil || lines[0].Proposal != "" || !strings.Contains(lines[0].Skipped, "nothing new") {
		t.Fatalf("again: %+v %v", lines, err)
	}
	// Changed and approved again while open: a new batch supersedes it.
	editFile(t, courier, path, "same due date", "same due date and time")
	courier.publish("renewals.md")
	r, err = courier.d.Approve(path, "", nil)
	if err != nil || len(r.Proposed) != 1 || r.Proposed[0].Re != first {
		t.Fatalf("superseding %+v %v", r.Proposed, err)
	}
	second := r.Proposed[0].Proposal

	// The courier is not the domain's owner; comments cannot carry either kind.
	cdom, _ := courier.teamFile(did)
	if _, err := courier.d.Adopt(AdoptRequest{Path: cdom, Proposal: second, All: true}); KindOf(err) != KindNotOwner {
		t.Fatalf("a member decided: %v", err)
	}
	if _, err := courier.d.AddEntry(EntryRequest{Path: cdom, Kind: bp.KindProposal, Body: "x"}); err == nil {
		t.Fatal("a proposal by hand")
	}

	courier.replicate(depot)
	if _, err := depot.d.Adopt(AdoptRequest{Path: dpath, Proposal: first, All: true}); KindOf(err) != KindAlreadyDecided {
		t.Fatalf("decided a superseded proposal: %v", err)
	}
	res, err := depot.d.Adopt(AdoptRequest{Path: dpath, Proposal: second, All: true, Decline: map[string]string{"loans#L3": "the desk still uses it"}})
	if err != nil {
		t.Fatal(err)
	}
	if res.Outcome != "partial" || res.Adopted["N1"] != "L4" || res.Adopted["loans#L2"] != "L2" || res.Adopted["renewal"] != "renewal" {
		t.Fatalf("adopt %+v", res)
	}
	raw := depot.read(filepath.Join(team, "loans-domain.md"))
	for _, want := range []string{"invariant L4: Online and desk renewals give the same due date and time", "invariant L2: A loan is renewed at most three times", "invariant L3: A copy", "term renewal: Another loan period"} {
		if !strings.Contains(raw, want) {
			t.Errorf("body lacks %q:\n%s", want, raw)
		}
	}
	if _, err := depot.d.Adopt(AdoptRequest{Path: dpath, Proposal: second, All: true}); KindOf(err) != KindAlreadyDecided {
		t.Fatalf("decided twice: %v", err)
	}
	// The release takes the decision up: the items are stamped.
	rel := depot.release(dpath, "renewals")
	f, _ := depot.d.Store.Load(dpath)
	var st *bp.ProposalState
	for _, s := range f.Doc.FileProposals() {
		if s.ID == second {
			st = &s
		}
	}
	if st == nil || st.Stamped != rel.Version || !st.Resolved() {
		t.Fatalf("not stamped: %+v", st)
	}

	// The blueprint sees what became of each item.
	depot.replicate(courier)
	v, err := courier.d.Document(context.Background(), courier.d.rel(path))
	if err != nil {
		t.Fatal(err)
	}
	lines := map[string]string{}
	for _, p := range v.Problems {
		if p.Rule[0] == 'A' {
			lines[p.Node] = p.Rule + " " + p.Message
		}
	}
	if !strings.HasPrefix(lines["N1"], "A001 N1: adopted as loans#L4 in v2") || !strings.HasPrefix(lines["loans#L3"], "A003") ||
		!strings.Contains(lines["loans#L3"], "the desk still uses it") || !strings.HasPrefix(lines["renewal"], "A001") {
		t.Fatalf("lines %q", lines)
	}
	// Approved again with N1 changed: a change of L4, based on that version.
	editFile(t, courier, path, "same due date and time", "same due date, time and branch")
	courier.publish("renewals.md")
	r, err = courier.d.Approve(path, "", nil)
	if err != nil || len(r.Proposed) != 1 || r.Proposed[0].Items != 1 {
		t.Fatalf("re-approval %+v %v", r.Proposed, err)
	}
	courier.replicate(depot)
	f, _ = depot.d.Store.Load(dpath)
	ps := f.Doc.FileProposals()
	last := ps[len(ps)-1].Proposal.Items
	if len(last) != 1 || last[0].Name != "loans#L4" || last[0].Case != bp.CaseChange || last[0].Base != rel.Version {
		t.Fatalf("change item %+v", last)
	}

	// A direct proposal by a member of the domain's team.
	pr, err := courier.d.Propose(must(courier.teamFile(did)), "```invariants v2\ninvariant D1: A fine never exceeds the copy's price\n```\n")
	if err != nil || pr.Items != 1 {
		t.Fatalf("direct %+v %v", pr, err)
	}
	if _, err := courier.d.Propose(must(courier.teamFile(did)), "Just a remark."); KindOf(err) != KindNothingProposed {
		t.Fatalf("a remark: %v", err)
	}
	// A domain with an open proposal does not move.
	courier.replicate(depot)
	if why := openProposals(must2(depot.d.Store.Load(dpath)).Doc); why == "" {
		t.Fatal("no open proposal")
	}
}

func must2[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
