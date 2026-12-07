package core

import (
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

const seedParent = "# Redelivery scheduling\n\n## Scope\nThe redelivery module.\n"

// Budding from a reviewer's copy gives a seed with its
// keys; the parent gains one signed budded entry with its plan unchanged;
// the backlink and the seed survive replication both ways.
func TestBudFromReviewerAndSync(t *testing.T) {
	_, ns := teamOfN(t, "alice@parcels.example", "bob@parcels.example")
	alice, bob := ns[0], ns[1]
	alice.write("plan.md", seedParent)
	waitIndexed(t, alice, 1)
	pid := alice.share("plan.md", bob)
	pname := bob.rel(pid)
	planBefore := bob.doc(pname).Plan()
	dev := bob.comment(pname, "scope", "The courier app needs the new rule too.")

	res, err := bob.d.Bud(BudRequest{Path: pname, From: dev.ID, Title: "Courier app rescheduling"})
	if err != nil {
		t.Fatal(err)
	}
	seed := bob.doc(res.Seed)
	parent := bob.doc(pname)
	if !seed.IsSeed() || seed.Owner() != bob.email || bob.d.Store.SeedParent(seed.KalkaID()).Doc.KalkaID() != parent.KalkaID() || res.Parent != pname {
		t.Fatalf("seed:\n%s", seed.Bytes())
	}
	if its := parent.Items(); parent.Plan() != planBefore || its[len(its)-1].Entry.Kind != bp.KindBudded {
		t.Fatalf("parent:\n%s", parent.Bytes())
	}

	// The backlink reaches the owner, and so does the seed: budded from a
	// team document, it is published to the team with its first version.
	bob.replicate(alice)
	seeds := alice.d.Seeds()
	if len(seeds) != 1 || seeds[0].Owner != bob.email || seeds[0].ParentRel != alice.rel(pid) || seeds[0].Mine || seeds[0].Active == "" {
		t.Fatalf("alice's pre-backlog %+v", seeds)
	}
	budded := 0
	for _, it := range alice.doc(alice.rel(pid)).Items() {
		if it.Entry.Kind == bp.KindBudded {
			budded++
		}
	}
	if budded != 1 {
		t.Fatalf("alice holds %d budded entries", budded)
	}
	// And back: alice comments, bob receives; the backlink stays one.
	alice.comment(alice.rel(pid), "scope", "Agreed, later.")
	alice.replicate(bob)
	n := 0
	for _, it := range bob.doc(pname).Items() {
		if it.Entry.Kind == bp.KindBudded {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d budded entries", n)
	}
}

// If the parent cannot be written, the seed exists and Backlink adds the
// entry later, naming the parent: the budded entry is the seed's only
// link to it. Nothing makes a second seed.
func TestBacklinkRetry(t *testing.T) {
	_, ns := teamOfN(t, "alice@parcels.example", "bob@parcels.example")
	alice := ns[0]
	alice.write("plan.md", seedParent)
	waitIndexed(t, alice, 1)
	pid := alice.share("plan.md")
	pname := alice.rel(pid)
	// Bud, then drop the backlink from the parent, as if the second
	// write had failed.
	res, err := alice.d.Bud(BudRequest{Path: pname, Title: "Locker pickup", Problem: "Recipients ask for lockers."})
	if err != nil {
		t.Fatal(err)
	}
	withID := alice.doc(pname)
	stripped := strings.SplitN(string(withID.Bytes()), "\n## Review log", 2)[0] + "\n"
	alice.write(pname, stripped)
	if len(alice.doc(pname).Items()) != 0 {
		t.Fatal("not stripped")
	}
	waitStored(t, alice, alice.path(pname), "Redelivery scheduling")
	if v := alice.d.Seeds(); len(v) != 1 || v[0].Parent != "" {
		t.Fatalf("a seed without its budded entry has no parent: %+v", v)
	}
	e, err := alice.d.Backlink(res.Seed, res.Parent, "")
	if err != nil || e == nil {
		t.Fatalf("backlink: %v", err)
	}
	if e2, err := alice.d.Backlink(res.Seed, res.Parent, ""); err != nil || e2 != nil {
		t.Fatalf("second backlink: %v %v", e2, err)
	}
	if v := alice.d.Seeds(); len(v) != 1 || v[0].Parent != pid {
		t.Fatalf("seeds after the backlink: %+v", v)
	}
}

// Seeds are split off team documents only: Personal holds no identity.
func TestBudFromPersonalRefused(t *testing.T) {
	w := newWorld(t)
	alice := w.node("alice@corp.com")
	alice.write("plan.md", seedParent)
	if _, err := alice.d.Bud(BudRequest{Path: "plan.md", Title: "Locker pickup", Problem: "p"}); KindOf(err) != KindNotShared {
		t.Fatalf("budded from Personal: %v", err)
	}
	if strings.Contains(string(alice.doc("plan.md").Bytes()), "kalka_id") {
		t.Fatal("the Personal parent was given an id")
	}
}

// Promotion by the owner only.
func TestPromoteSeed(t *testing.T) {
	_, ns := teamOfN(t, "alice@parcels.example", "bob@parcels.example")
	alice, bob := ns[0], ns[1]
	alice.write("plan.md", seedParent)
	waitIndexed(t, alice, 1)
	pid := alice.share("plan.md", bob)
	res, err := alice.d.Bud(BudRequest{Path: alice.rel(pid), Title: "Locker pickup", Problem: "Recipients ask for lockers."})
	if err != nil {
		t.Fatal(err)
	}
	sid := alice.doc(res.Seed).KalkaID()
	alice.replicate(bob)
	if err := bob.d.Promote(bob.rel(sid)); err == nil || !strings.Contains(err.Error(), "only the owner") {
		t.Fatalf("reviewer promoted: %v", err)
	}
	name := alice.rel(sid)
	if err := alice.d.Promote(name); err != nil {
		t.Fatal(err)
	}
	if d := alice.doc(name); d.IsSeed() || d.Kind() != bp.KindBlueprint {
		t.Fatalf("kind %q", d.Kind())
	}
}
