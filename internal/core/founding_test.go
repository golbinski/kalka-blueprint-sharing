package core

// Founding a subdomain (spec 6.21): a for block naming a new node is a
// request to the owners of the team the node would live in.

import (
	"context"
	"os"
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

func nightPlan(parent, forRef string) string {
	return "---\nkalka_parent: " + parent + "\n---\n# Night pickup\n\n## Plan\n\nOpen at night.\n\n" +
		"```invariants v2\nfor " + forRef + "\n\ninvariant NP1: A night locker opens only with a code sent that day\n  verified-by gh:test/night_test.py#L5\n```\n\n" +
		"```glossary v2\nfor " + forRef + "\nterm night locker: A locker that opens after the depot closes\n```\n"
}

func publishIn(t *testing.T, n *node, file, team, want string) string {
	t.Helper()
	waitStored(t, n, n.path(file), want)
	r, err := n.d.Publish(n.path(file), team, "")
	if err != nil {
		t.Fatal(err)
	}
	return r.Path
}

func TestFounding(t *testing.T) {
	x := twoTeams(t)
	x.ewa.write("lockers-domain.md", lockersDomainDoc)
	dom := publishIn(t, x.ewa, "lockers-domain.md", "parcel-ops", "locker bank")
	roundIn(t, x.ewa, x.marek, x.ops)

	// In the blueprint's own team: the request lives in its own log.
	x.marek.write("night.md", nightPlan("parcel-ops/lockers@v1", "lockers.night"))
	bpPath := publishIn(t, x.marek, "night.md", "parcel-ops", "Night pickup")
	r, err := x.marek.d.Approve(bpPath, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Proposed) != 1 || !r.Proposed[0].Founding || r.Proposed[0].Domain != "parcel-ops/lockers.night" || r.Proposed[0].Items != 2 {
		t.Fatalf("proposed %+v", r.Proposed)
	}
	req := r.Proposed[0].Proposal
	if again, _ := x.marek.d.ProposeFrom(bpPath); again[0].Proposal != "" {
		t.Fatalf("requested twice %+v", again)
	}
	// Only an owner of the target team answers.
	if _, err := x.marek.d.Found(FoundRequest{Path: bpPath, Request: req}); KindOf(err) != KindNotTeamOwner {
		t.Fatalf("a member answered: %v", err)
	}
	roundIn(t, x.marek, x.ewa, x.ops)
	ep := must(x.ewa.teamFile(must2(x.marek.d.Store.Load(bpPath)).Doc.KalkaID()))
	v, err := x.ewa.d.Document(context.Background(), x.ewa.d.rel(ep))
	if err != nil || len(v.Foundings) != 1 || !v.Foundings[0].CanAnswer || !v.Foundings[0].Open {
		t.Fatalf("foundings %+v %v", v.Foundings, err)
	}
	res, err := x.ewa.d.Found(FoundRequest{Path: ep, Request: req})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(res.Path)
	for _, want := range []string{"kalka_id: " + res.ID, "kalka_parent: parcel-ops/lockers@v1", "kalka_domain: lockers.night", "invariant NP1: A night locker", "term night locker:"} {
		if !strings.Contains(string(raw), want) {
			t.Errorf("new document lacks %q:\n%s", want, raw)
		}
	}
	if _, err := x.ewa.d.Found(FoundRequest{Path: ep, Request: req, Decline: true}); KindOf(err) != KindAlreadyDecided {
		t.Fatalf("answered twice: %v", err)
	}
	// Published, its first release stamps its own decision.
	pub, err := x.ewa.d.Publish(res.Path, "parcel-ops", "")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := x.ewa.d.Store.Load(pub.Path)
	if f.Doc.KalkaID() != res.ID {
		t.Fatalf("the id changed: %s", f.Doc.KalkaID())
	}
	ps := f.Doc.FileProposals()
	if len(ps) != 1 || ps[0].Stamped != 1 || ps[0].Outcome() != "founded" {
		t.Fatalf("own record %+v", ps)
	}
	// The parent is informed.
	pv, _ := x.ewa.d.Document(context.Background(), x.ewa.d.rel(dom))
	if pv.Domain == nil || len(pv.Domain.Children) != 1 || pv.Domain.Children[0] != "parcel-ops/lockers.night" {
		t.Fatalf("children %+v", pv.Domain)
	}
	extends := false
	for _, row := range x.ewa.d.Domains() {
		extends = extends || row.Domain == "lockers.night" && row.Extends == "parcel-ops/lockers"
	}
	if !extends {
		t.Error("no extends line")
	}

	// In another team: the request lives in the parent's log there.
	x.ewa.write("desk.md", nightPlan("parcel-ops/lockers@v1", "parcel-ops/lockers.desk"))
	deskPath := publishIn(t, x.ewa, "desk.md", "library-desk", "Night pickup")
	r, err = x.ewa.d.Approve(deskPath, "", nil)
	if err != nil || len(r.Proposed) != 1 || !r.Proposed[0].Founding {
		t.Fatalf("other team %+v %v", r.Proposed, err)
	}
	df, _ := x.ewa.d.Store.Load(dom)
	if v := x.ewa.d.foundingViews(df.Doc); len(v) != 1 || v[0].Proposal.Target != "parcel-ops/lockers.desk" {
		t.Fatalf("parent's log %+v", v)
	}
	if _, err := x.ewa.d.Found(FoundRequest{Path: dom, Request: r.Proposed[0].Proposal, Decline: true, Reason: "the desk closes at night"}); err != nil {
		t.Fatal(err)
	}
	df, _ = x.ewa.d.Store.Load(dom)
	if v := x.ewa.d.foundingViews(df.Doc); v[0].Outcome != "declined" || openProposals(df.Doc) != "" {
		t.Fatalf("declined %+v", v)
	}

	// Neither the blueprint nor the parent lives in the target team.
	x.ewa.write("far.md", nightPlan("parcel-ops/lockers@v1", "far-team/lockers.far"))
	farPath := publishIn(t, x.ewa, "far.md", "library-desk", "Night pickup")
	if _, err := x.ewa.d.Approve(farPath, "", nil); KindOf(err) != KindFoundingUnreachable {
		t.Fatalf("unreachable: %v", err)
	}
	if a := x.ewa.d.approvalAt(farPath, must2(x.ewa.d.Store.Load(farPath)).Doc); a.State != bp.ApprovalDraft {
		t.Fatalf("approved anyway: %+v", a)
	}
}
