package core

// Snapshots of every team document (spec 6.19): every released version is
// kept under the team folder's .kalka/snapshots/, the plan only, keyed by
// kalka_id, version and plan hash, and only while it matches a release
// that counts in the chain.

import (
	"slices"
	"sort"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/merge"
	"github.com/golbinski/kalka/internal/store"
	"github.com/golbinski/kalka/internal/syncproto"
)

// snaps is the snapshot store of a held team.
func (d *Node) snaps(h *held) store.Snapshots { return d.Store.SnapshotsAt(h.dir.Dir) }

// counted maps each version that counts in doc's chain to its plan hash.
func counted(h *held, doc *bp.Document) map[int64]string {
	return countedIn(merge.Releases(entriesOf(doc), doc.KalkaID(), h.team()))
}

// keepSnapshots keeps the head version of doc, written at path, when the
// file holds the head's plan, and drops the kept versions that no longer
// count with the plan kept: a version voided, or re-issued with another
// plan after a reassignment (spec 20.4), comes again from a peer.
func (d *Node) keepSnapshots(h *held, path string, doc *bp.Document) {
	id := doc.KalkaID()
	if id == "" {
		return
	}
	sn := d.snaps(h)
	ch := merge.Releases(entriesOf(doc), id, h.team())
	if head, ok := ch.Head(); ok && !head.Release.Deleted && head.Release.Plan == doc.PlanHash() {
		if raw, err := store.PlanOnly(doc); err != nil {
			d.logf("snapshot of %s v%d: %v", path, head.Release.Version, err)
		} else if err := sn.Put(id, head.Release.Version, raw); err != nil {
			d.logf("snapshot of %s v%d: %v", path, head.Release.Version, err)
		}
	}
	d.pruneSnapshots(h, doc)
}

// pruneSnapshots drops the kept versions of doc that do not match a
// release that counts.
func (d *Node) pruneSnapshots(h *held, doc *bp.Document) {
	sn, want := d.snaps(h), counted(h, doc)
	for v, plan := range sn.Plans(doc.KalkaID()) {
		if want[v] != plan {
			if err := sn.Remove(doc.KalkaID(), v); err != nil {
				d.logf("dropping v%d of %s: %v", v, doc.KalkaID(), err)
			}
		}
	}
}

// snapInventory lists the kept versions of the team's documents that
// count in their chains, a moved document's included (its stub keeps the
// release entries): what this side can give (spec 20.3).
func (d *Node) snapInventory(h *held, set map[string]teamDoc) []syncproto.SnapItem {
	sn := d.snaps(h)
	var out []syncproto.SnapItem
	for _, id := range sn.IDs() {
		td, ok := set[strings.ToLower(id)]
		if !ok || td.pending {
			continue
		}
		want := countedIn(td.chain)
		for v, plan := range sn.Plans(id) {
			if want[v] == plan {
				out = append(out, syncproto.SnapItem{ID: td.item.ID, Version: v, Plan: plan})
			}
		}
	}
	sortSnaps(out)
	return out
}

func sortSnaps(s []syncproto.SnapItem) {
	sort.Slice(s, func(i, j int) bool {
		if s[i].ID != s[j].ID {
			return s[i].ID < s[j].ID
		}
		return s[i].Version < s[j].Version
	})
}

// countedIn maps each version that counts in a chain to its plan hash.
func countedIn(ch merge.ReleaseChain) map[int64]string {
	out := map[int64]string{}
	for _, l := range ch.Releases {
		if !l.Release.Deleted {
			out[l.Release.Version] = l.Release.Plan
		}
	}
	return out
}

// snapWants are the versions to ask for: those the peer keeps that this
// side does not, of a document it holds and whose chain counts them, or
// of a document it is about to receive (checked when the version comes).
func snapWants(set map[string]teamDoc, mine, theirs []syncproto.SnapItem, docWants []string) []syncproto.SnapItem {
	have := map[syncproto.SnapItem]bool{}
	for _, s := range mine {
		have[s] = true
	}
	var out []syncproto.SnapItem
	for _, s := range theirs {
		s.ID = strings.ToLower(s.ID)
		if have[s] || s.Version < 1 {
			continue
		}
		if td, ok := set[s.ID]; ok && !td.pending {
			if countedIn(td.chain)[s.Version] == s.Plan {
				out = append(out, s)
			}
			continue
		}
		if slices.Contains(docWants, s.ID) {
			out = append(out, s)
		}
	}
	return out
}

// takeSnapshot keeps a received version when its plan is the one a
// release that counts names for that version: a signed but void release
// is not enough (spec 6.19).
func (d *Node) takeSnapshot(h *held, s syncproto.TeamSnap) bool {
	raw := []byte(s.Content)
	if len(raw) > store.MaxSnapshot || store.PlanHashOf(raw) != s.Plan {
		return false
	}
	td, ok := d.replicaDoc(h, s.KalkaID)
	if !ok || td.pending || countedIn(td.chain)[s.Version] != s.Plan {
		return false
	}
	if err := d.snaps(h).Put(td.item.ID, s.Version, raw); err != nil {
		d.logf("keeping v%d of %s: %v", s.Version, td.item.ID, err)
		return false
	}
	return true
}
