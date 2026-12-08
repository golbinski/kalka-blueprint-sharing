package core

// Team domain documents (spec 6.12): their list, the version a blueprint
// references, comments a release incorporated, and local snapshots.

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/merge"
	"github.com/golbinski/kalka/internal/store"
)

// DomainInfo is what the document view shows of a domain document.
type DomainInfo struct {
	Name string `json:"name"`
	Team string `json:"team"`
	// Version is the highest valid release; Versions the snapshots kept
	// here; Viewing the snapshot shown, 0 for the live file.
	Version  int64   `json:"version"`
	Versions []int64 `json:"versions"`
	Viewing  int64   `json:"viewing,omitempty"`
	// Owner releases the next version, "" when nobody may (a dispute).
	Owner string `json:"owner,omitempty"`
	// Parent is the parent version the node pins (kalka_parent), and
	// ParentLatest the newest version of the parent held here: newer than
	// the pin is "parent newer" (spec 6.12). ParentRel is the parent's
	// live document.
	Parent       string `json:"parent,omitempty"`
	ParentLatest int64  `json:"parent_latest,omitempty"`
	ParentRel    string `json:"parent_rel,omitempty"`
	// Children are the subdomains held here that name this node's domain
	// as their parent, <team>/<domain>, of any team: "<child> extends
	// <parent>" (spec 6.21).
	Children []string `json:"children,omitempty"`
	// Proposals are the proposals filed on this domain, oldest first
	// (spec 6.21); CanPropose and CanAdopt say whether the local user may
	// file one, and decide one.
	Proposals  []ProposalView `json:"proposals,omitempty"`
	CanPropose bool           `json:"can_propose,omitempty"`
	CanAdopt   bool           `json:"can_adopt,omitempty"`
}

// ProposalView is a proposal on a domain as the view shows it: its state,
// the outcome in a word, and the source blueprint when it is held here.
type ProposalView struct {
	bp.ProposalState
	Outcome     string `json:"outcome"`
	Open        bool   `json:"open"`
	SourceRel   string `json:"source_rel,omitempty"`
	SourceTitle string `json:"source_title,omitempty"`
}

// DomainRefView is a blueprint's `kalka_domain:` reference (spec 6.12).
type DomainRefView struct {
	Ref     string `json:"ref"`
	Team    string `json:"team"`
	Domain  string `json:"domain"`
	Version int64  `json:"version"`
	// Latest is the newest version held here; Rel the live domain
	// document. Held is false when no document of that domain is here.
	Latest    int64  `json:"latest,omitempty"`
	Rel       string `json:"rel,omitempty"`
	Held      bool   `json:"held"`
	Missing   bool   `json:"missing,omitempty"`   // the pinned version is not kept here
	Ambiguous bool   `json:"ambiguous,omitempty"` // two teams held here have that name, or two documents claim the domain
}

// DomainRow is one domain document in `kalka domains` and the Domains view.
type DomainRow struct {
	Team       string  `json:"team"`
	Domain     string  `json:"domain"`
	Title      string  `json:"title"`
	Path       string  `json:"path"`
	Rel        string  `json:"rel"`
	Version    int64   `json:"version"`
	Owner      string  `json:"owner,omitempty"` // who releases the next version
	You        bool    `json:"you,omitempty"`   // you are the owner
	Unreleased bool    `json:"unreleased,omitempty"`
	Open       int     `json:"open"` // comments no release incorporated
	Versions   []int64 `json:"versions"`
	// Extends is the parent node, <team>/<domain>: "<child> extends
	// <parent>" (spec 6.21), founded or made by hand.
	Extends string `json:"extends,omitempty"`
}

// Domains lists the domain documents held here.
func (d *Node) Domains() []DomainRow {
	out := []DomainRow{}
	for _, in := range d.Store.List() {
		if in.Domain == "" || in.Duplicate {
			continue
		}
		f, err := d.Store.Load(in.Path)
		if err != nil {
			continue
		}
		r := DomainRow{Team: in.Team, Domain: in.Domain, Title: in.Title, Path: in.Path, Rel: d.rel(in.Path), Versions: d.Store.Snapshots(in.Path)}
		if up, ok := f.Doc.DomainParent(); ok {
			r.Extends = up.Team + "/" + up.Domain
		}
		if r.Versions == nil {
			r.Versions = []int64{}
		}
		if h, err := d.heldAt(in.Path); err == nil && h.dir.Name == in.Team {
			team := h.team()
			ch := merge.Releases(entriesOf(f.Doc), f.Doc.KalkaID(), team)
			head, ok := ch.Head()
			r.Unreleased = !ok || head.Release.Plan != f.Doc.PlanHash()
			if ok {
				r.Version = head.Release.Version
			}
			r.Owner, _ = nextReleaser(ch, f.Doc.Owner())
			r.You = r.Owner != "" && bp.SameEmail(r.Owner, d.self.Email)
			inc := incorporated(ch)
			for _, e := range entriesOf(f.Doc) {
				if e.Valid() && e.Kind != bp.KindRelease && e.ReplyTo() == "" && inc[e.ID] == 0 {
					r.Open++
				}
			}
		}
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Team != out[j].Team {
			return out[i].Team < out[j].Team
		}
		return out[i].Domain < out[j].Domain
	})
	return out
}

// incorporated maps entry ids to the version whose valid release
// incorporated them.
func incorporated(ch merge.ReleaseChain) map[string]int64 {
	out := map[string]int64{}
	for _, l := range ch.Releases {
		for _, id := range l.Release.Incorporates {
			if out[id] == 0 {
				out[id] = l.Release.Version
			}
		}
	}
	return out
}

// domainInfo describes a domain document for the view; viewing is the
// snapshot shown, 0 for the live file.
func (d *Node) domainInfo(live string, doc *bp.Document, viewing int64) (*DomainInfo, map[string]int64) {
	if !doc.IsDomain() {
		return nil, nil
	}
	di := &DomainInfo{Name: doc.DomainName(), Team: doc.Team(), Versions: d.Store.Snapshots(live), Viewing: viewing}
	if di.Versions == nil {
		di.Versions = []int64{}
	}
	sd := storeDomains{d}
	if up, ok := doc.DomainParent(); ok {
		di.Parent = up.String()
		di.ParentLatest = sd.Latest(doc.Team(), up.Domain)
		if docs := d.Store.FindDomain(doc.Team(), up.Domain); len(docs) > 0 {
			di.ParentRel = d.rel(docs[0].Path)
		}
	}
	for _, c := range sd.Children(doc.Team(), doc.DomainName()) {
		di.Children = append(di.Children, c.Team()+"/"+c.DomainName())
	}
	h, err := d.heldAt(live)
	if err != nil || h.dir.Name != doc.Team() {
		return di, nil
	}
	team := h.team()
	ch := merge.Releases(entriesOf(doc), doc.KalkaID(), team)
	if head, ok := ch.Head(); ok {
		di.Version = head.Release.Version
	}
	di.Owner, _ = nextReleaser(ch, doc.Owner())
	if viewing == 0 && di.Version > 0 {
		di.CanPropose = h.isMember(d.self.Email, d.pub)
		head, _ := ch.Head()
		di.CanAdopt = di.Owner != "" && bp.SameEmail(di.Owner, d.self.Email) && bp.SameEmail(head.Release.Owner, d.self.Email)
		for _, s := range doc.FileProposals() {
			if s.Proposal.Found != "" {
				continue // a founding request: Foundings lists it
			}
			v := ProposalView{ProposalState: s, Outcome: s.Outcome(), Open: s.Open()}
			if id := s.Proposal.SourceID; id != "" {
				if f, err := d.Store.Find(id); err == nil && f != nil {
					v.SourceRel, v.SourceTitle = d.rel(f.Path), f.Doc.Title()
				}
			}
			di.Proposals = append(di.Proposals, v)
		}
	}
	return di, incorporated(ch)
}

// domainRef resolves a blueprint's `kalka_domain:` reference against the domain
// documents held here.
func (d *Node) domainRef(doc *bp.Document) *DomainRefView {
	ref, ok := doc.DomainRef()
	if !ok {
		return nil
	}
	v := &DomainRefView{Ref: ref.String(), Team: ref.Team, Domain: ref.Domain, Version: ref.Version}
	n := 0
	for _, t := range d.teamDirs() {
		if t.Name == ref.Team {
			n++
		}
	}
	docs := d.Store.FindDomain(ref.Team, ref.Domain)
	// Two teams of that name, or two documents claiming the domain (spec 6.12).
	v.Ambiguous = n > 1 || len(docs) > 1
	if len(docs) == 0 {
		return v
	}
	in := docs[0]
	v.Held, v.Rel = true, d.rel(in.Path)
	f, err := d.Store.Load(in.Path)
	if err != nil {
		return v
	}
	v.Latest = f.Doc.DomainVersion()
	if h, err := d.heldByName(ref.Team); err == nil {
		ch := merge.Releases(entriesOf(f.Doc), f.Doc.KalkaID(), h.team())
		if head, ok := ch.Head(); ok {
			v.Latest = head.Release.Version
		}
	}
	held := v.Latest == ref.Version
	for _, s := range d.Store.Snapshots(in.Path) {
		held = held || s == ref.Version
		v.Latest = max(v.Latest, s)
	}
	v.Missing = !held
	return v
}

// DocumentAt is Document for a kept version of a team document (spec
// 6.19).
func (d *Node) DocumentAt(ctx context.Context, path string, version int64) (*DocView, error) {
	if version <= 0 {
		return d.Document(ctx, path)
	}
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return nil, err
	}
	snap, err := d.Store.Snapshot(f.Path, version)
	if err != nil {
		return nil, err
	}
	return d.docView(ctx, f.Path, snap, version)
}

// storeDomains reads domain versions for the checker from the documents
// held here, exactly as check.Folder reads them from files (spec 6.19,
// 12.4): a version is the snapshot of a release that counts as the file
// says, or a live document holding that release's plan, or a document
// with no releases standing for the version it names. A snapshot wins
// over a live file; between equals, the first path.
type storeDomains struct{ d *Node }

// versions maps each version of team/domain held here to its document.
func (s storeDomains) versions(team, domain string) map[int64]*bp.Document {
	out := map[int64]*bp.Document{}
	snap := map[int64]bool{}
	put := func(v int64, doc *bp.Document, isSnap bool) {
		if _, ok := out[v]; ok && (snap[v] || !isSnap) {
			return
		}
		out[v], snap[v] = doc, isSnap
	}
	for _, in := range s.d.Store.FindDomain(team, domain) {
		f, err := s.d.Store.Load(in.Path)
		if err != nil {
			continue
		}
		releases := f.Doc.FileReleases()
		if len(releases) == 0 {
			if v := f.Doc.DomainVersion(); v > 0 {
				put(v, f.Doc, false)
			}
			continue
		}
		for _, r := range releases {
			switch {
			case r.Deleted:
			case r.Plan == f.Doc.PlanHash():
				put(r.Version, f.Doc, false)
			default:
				if sd, err := s.d.Store.Snapshot(f.Path, r.Version); err == nil && sd.PlanHash() == r.Plan {
					put(r.Version, sd, true)
				}
			}
		}
	}
	// A domain that moved away keeps its versions here: its tombstone
	// holds the release chain, its snapshots the plans (spec 20.6).
	for _, m := range s.movedStubs(team, domain) {
		sn := s.d.Store.SnapshotsAt(m.dir)
		for _, r := range m.stub.FileReleases() {
			if r.Deleted {
				continue
			}
			if raw, ok := sn.Get(m.stub.KalkaID(), r.Version); ok && store.PlanHashOf(raw) == r.Plan {
				if sd, err := bp.Parse(raw); err == nil {
					put(r.Version, sd, true)
				}
			}
		}
	}
	return out
}

// movedStub is the tombstone of a domain that moved away, in its team's
// folder.
type movedStub struct {
	dir  string
	stub *bp.Document
}

// movedStubs are the tombstones of team/domain with kalka_moved_to.
func (s storeDomains) movedStubs(team, domain string) []movedStub {
	var out []movedStub
	for _, t := range s.d.teamDirs() {
		if t.Name != team {
			continue
		}
		dir := filepath.Join(t.Dir, ".kalka", "tombstones")
		es, _ := os.ReadDir(dir)
		for _, e := range es {
			raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
			if err != nil {
				continue
			}
			stub, err := bp.Parse(raw)
			if err == nil && stub.IsDomain() && stub.DomainName() == domain && stub.MovedTo() != "" {
				out = append(out, movedStub{t.Dir, stub})
			}
		}
	}
	return out
}

// DomainLog implements check.Logs: the live document of team/domain.
func (s storeDomains) DomainLog(team, domain string) *bp.Document {
	for _, in := range s.d.Store.FindDomain(team, domain) {
		if in.Duplicate {
			continue
		}
		if f, err := s.d.Store.Load(in.Path); err == nil && f.Doc.IsDomain() {
			return f.Doc
		}
	}
	return nil
}

// Moved implements check.Moves: where a domain with no live document
// here moved, from its tombstone.
func (s storeDomains) Moved(team, domain string) (string, int64, bool) {
	for _, in := range s.d.Store.FindDomain(team, domain) {
		if !in.Duplicate {
			return "", 0, false
		}
	}
	for _, m := range s.movedStubs(team, domain) {
		to, _, ok := strings.Cut(m.stub.MovedTo(), "/")
		if !ok {
			continue
		}
		var head int64
		for _, r := range m.stub.FileReleases() {
			if !r.Deleted {
				head = max(head, r.Version)
			}
		}
		return to, head + 1, true
	}
	return "", 0, false
}

func (s storeDomains) Version(team, domain string, v int64) *bp.Document {
	return s.versions(team, domain)[v]
}

func (s storeDomains) Latest(team, domain string) int64 {
	var latest int64
	for v := range s.versions(team, domain) {
		latest = max(latest, v)
	}
	return latest
}

// Children are the live documents of the domains whose parent is domain
// (check.Siblings).
func (s storeDomains) Children(team, domain string) []*bp.Document {
	var out []*bp.Document
	for _, in := range s.d.Store.List() {
		if in.Domain == "" || in.Duplicate {
			continue
		}
		f, err := s.d.Store.Load(in.Path)
		if err != nil {
			continue
		}
		// Any team's: a subdomain may sit under another team's node.
		if up, ok := f.Doc.DomainParent(); ok && up.Domain == domain && (team == "" || up.Team == team) {
			out = append(out, f.Doc)
		}
	}
	return out
}

// blueprintsOf are the held blueprints whose `kalka_domain:` names dom's
// team and domain, by path relative to the folder.
func (d *Node) blueprintsOf(dom *bp.Document) map[string]*bp.Document {
	out := map[string]*bp.Document{}
	name, team := dom.DomainName(), dom.Team()
	if name == "" {
		return out
	}
	for _, in := range d.Store.List() {
		if in.Domain != "" || in.ParseError != "" {
			continue
		}
		f, err := d.Store.Load(in.Path)
		if err != nil {
			continue
		}
		if ref, ok := f.Doc.DomainRef(); ok && ref.Domain == name && (team == "" || ref.Team == team) {
			out[d.rel(in.Path)] = f.Doc
		}
	}
	return out
}

// DomainImpact is what releasing the current text of the domain document
// at path would mean for the held blueprints referencing it (spec 11.1):
// invariants they rely on that it removes (I040), aliases it introduces
// that they use (G030).
func (d *Node) DomainImpact(path string) ([]check.Affected, error) {
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return nil, err
	}
	if !f.Doc.IsDomain() {
		return nil, fmt.Errorf("%s is not a domain document", f.Path)
	}
	return check.Impact(f.Doc, d.blueprintsOf(f.Doc), storeDomains{d}), nil
}
