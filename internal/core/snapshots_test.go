package core

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/store"
	"github.com/golbinski/kalka/internal/syncproto"
)

// Every released version is kept under the team's .kalka/snapshots and
// replicates version by version: a member who missed v1 gets it after the
// document; a deletion for the team drops them all (spec 6.19, 20.3, 20.6).
func TestSnapshotsReplicate(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example", "courier@parcels.example")
	depot, courier := ns[0], ns[1]
	path := depot.writeDomain("parcels-lockers-domain.md")
	depot.release(path, "")
	editFile(t, depot, path, "the lockers at one depot.", "the lockers at one depot, numbered.")
	depot.release(path, "numbering")
	if got := depot.d.Store.Snapshots(path); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("depot keeps %v", got)
	}
	f, _ := depot.d.Store.Load(path)
	id := f.Doc.KalkaID()

	res := depot.replicate(courier)
	cpath, _ := courier.teamFile(id)
	if got := courier.d.Store.Snapshots(cpath); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("courier keeps %v (%+v)", got, res)
	}
	if v1, err := courier.d.DocumentAt(context.Background(), courier.d.rel(cpath), 1); err != nil || v1 == nil {
		t.Fatalf("v1 at the courier: %v", err)
	}
	// Equal now: a second session finds nothing to send.
	if res := depot.replicate(courier); !res.Equal {
		t.Fatalf("not equal after the versions: %+v", res)
	}

	// Stray edits on the courier, who does not own it: what others are
	// checked against is still the released v2.
	editFile(t, courier, cpath, "numbered.", "numbered, stray.")
	waitStored(t, courier, cpath, "stray")
	live, _ := courier.d.Store.Load(cpath)
	if got := courier.d.released(cpath, live.Doc); strings.Contains(got.Body(), "stray") || !strings.Contains(got.Body(), "numbered") {
		t.Fatalf("released content:\n%s", got.Body())
	}
	// A version no counting release names is not kept.
	h := heldOf(courier)
	raw, _ := courier.d.snaps(h).Get(id, 2)
	forged := strings.Replace(string(raw), "numbered", "forged", 1)
	if courier.d.takeSnapshot(h, syncproto.TeamSnap{KalkaID: id, Version: 2, Plan: store.PlanHashOf([]byte(forged)), Content: forged}) {
		t.Fatal("a version with another plan was kept")
	}
	if courier.d.takeSnapshot(h, syncproto.TeamSnap{KalkaID: id, Version: 3, Plan: store.PlanHashOf(raw), Content: string(raw)}) {
		t.Fatal("a version never released was kept")
	}

	if err := depot.d.Delete(path); err != nil {
		t.Fatal(err)
	}
	depot.replicate(courier)
	if got := depot.d.snaps(heldOf(depot)).IDs(); len(got) != 0 {
		t.Fatalf("depot still keeps %v", got)
	}
	if got := courier.d.snaps(heldOf(courier)).IDs(); len(got) != 0 {
		t.Fatalf("courier still keeps %v", got)
	}
}

func heldOf(n *node) *held {
	n.w.t.Helper()
	h, err := n.d.heldTeam(n.team())
	if err != nil {
		n.w.t.Fatal(err)
	}
	return h
}
