package core

// Adoption (spec 6.21): approving a blueprint proposes what its for
// blocks do to each domain node, as a proposal entry in that node's
// domain document; any member of a domain's team may propose directly;
// the domain owner answers each proposal once with a decision, which
// merges the adopted items into the body as unreleased edits, and the
// next release stamps them.

import (
	"errors"
	"fmt"

	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/golbinski/kalka/internal/addr"
	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/fsutil"
	"github.com/golbinski/kalka/internal/merge"
)

// ProposeLine says what happened to one for node of a blueprint: the
// proposal written, or why none was.
type ProposeLine struct {
	Node     string `json:"node"`
	Domain   string `json:"domain,omitempty"` // <team>/<domain>
	Proposal string `json:"proposal,omitempty"`
	Items    int    `json:"items,omitempty"`
	Re       string `json:"re,omitempty"`
	// Skipped says why nothing was proposed: not in the team, not held,
	// nothing new since the last proposal.
	Skipped string `json:"skipped,omitempty"`
	// Founding is set when the proposal is a request to found the node.
	Founding bool `json:"founding,omitempty"`
}

// domainTarget is the live domain document a proposal goes to, in a team
// the local user belongs to.
type domainTarget struct {
	h    *held
	path string
	doc  *bp.Document
}

// domainTargetOf finds the live document of team/domain held here, or
// says why it cannot be written: not held, or not a member.
func (d *Node) domainTargetOf(team, domain string) (*domainTarget, error) {
	var heldDir bool
	for _, t := range d.teamDirs() {
		if t.Name == team {
			heldDir = true
		}
	}
	h, err := d.heldByName(team)
	if err != nil {
		if heldDir {
			return nil, &Error{Kind: KindNotMember, Msg: fmt.Sprintf("you are not in %s; ask one of its owners for an invite", team)}
		}
		return nil, &Error{Kind: KindDomainNotHeld, Msg: fmt.Sprintf("%s is not held here: you are not in %s", domain, team)}
	}
	for _, in := range d.Store.FindDomain(team, domain) {
		if in.Duplicate || !inDir(h.dir.Dir, in.Path) {
			continue
		}
		f, err := d.Store.Load(in.Path)
		if err == nil && f.Doc.IsDomain() && f.Doc.KalkaID() != "" && !f.Doc.Deleted() {
			return &domainTarget{h: h, path: f.Path, doc: f.Doc}, nil
		}
	}
	return nil, &Error{Kind: KindDomainNotHeld, Msg: fmt.Sprintf("no released document of %s/%s is held here", team, domain)}
}

// addDomainEntry appends a signed entry built by mk to the domain
// document at path, after edit changes its body (nil: unchanged).
func (d *Node) addDomainEntry(t *domainTarget, edit func(raw []byte) ([]byte, error), mk func(doc *bp.Document) (*bp.Entry, error)) (*bp.Entry, error) {
	id := t.doc.KalkaID()
	unlock, ok := d.Store.Lock(id, 10*time.Second)
	if !ok {
		return nil, errors.New("the domain document is busy in a sync; try again")
	}
	defer unlock()
	for attempt := 0; ; attempt++ {
		f, err := d.Store.Load(t.path)
		if err != nil {
			return nil, err
		}
		raw := f.Raw
		if edit != nil {
			if raw, err = edit(raw); err != nil {
				return nil, err
			}
		}
		doc, err := bp.Parse(raw)
		if err != nil {
			return nil, err
		}
		e, err := mk(doc)
		if err != nil {
			return nil, err
		}
		if err := doc.AddEntry(e); err != nil {
			return nil, err
		}
		err = d.Store.Update(f, doc)
		if errors.Is(err, fsutil.ErrChanged) && attempt < 3 {
			continue
		}
		if err != nil {
			return nil, err
		}
		d.pushTeam(t.h.dir.Team)
		d.bus.Publish(BusEvent{Type: "folder"})
		return e, nil
	}
}

// approvedOf is the approved version of the team blueprint at path and
// its plan, or an error when it is not approved.
func (d *Node) approvedOf(path string, doc *bp.Document) (int64, string, error) {
	return d.approvedBy(path, doc, true)
}

// approvedBy is approvedOf; owner requires the local user to be the owner
// the approved version names (false: the domain owner starting it).
func (d *Node) approvedBy(path string, doc *bp.Document, owner bool) (int64, string, error) {
	a := d.approvalAt(path, doc)
	if a.State != bp.ApprovalApproved && a.State != bp.ApprovalChanged {
		return 0, "", &Error{Kind: KindNotApproved, Msg: fmt.Sprintf("%s is not approved; approve it first (`kalka approve`)", d.rel(path))}
	}
	h, err := d.heldAt(path)
	if err != nil {
		return 0, "", err
	}
	for _, l := range merge.Releases(entriesOf(doc), doc.KalkaID(), h.team()).Releases {
		if l.Release.Version == a.Version {
			if owner && !bp.SameEmail(l.Release.Owner, d.self.Email) {
				return 0, "", &Error{Kind: KindNotOwner, Msg: fmt.Sprintf("version %d names %s as its owner, who proposes it", a.Version, l.Release.Owner)}
			}
			return a.Version, l.Release.Plan, nil
		}
	}
	return 0, "", &Error{Kind: KindNotApproved, Msg: "the approved version is not held"}
}

// ProposeFrom writes the proposals of the approved blueprint at path,
// one per for node, holding only items new or changed since what it
// proposed before (spec 6.21). It is idempotent: what was proposed and is
// unchanged is not proposed again. Approving calls it; `kalka propose
// --blueprint` runs it again.
func (d *Node) ProposeFrom(path string) ([]ProposeLine, error) {
	return d.proposeFrom(path, true, "")
}

// proposeFrom proposes the blueprint's for nodes, or only the one whose
// domain is only (<team>/<domain>); owner as for approvedBy.
func (d *Node) proposeFrom(path string, owner bool, only string) ([]ProposeLine, error) {
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return nil, err
	}
	h, err := d.heldAt(f.Path)
	if err != nil || f.Doc.KalkaID() == "" {
		return nil, &Error{Kind: KindNotShared, Msg: fmt.Sprintf("%s is not a team document", d.rel(f.Path))}
	}
	version, plan, err := d.approvedBy(f.Path, f.Doc, owner)
	if err != nil {
		return nil, err
	}
	// The plan as approved: its snapshot when the file moved on.
	doc := f.Doc
	if doc.PlanHash() != plan {
		snap, err := d.Store.Snapshot(f.Path, version)
		if err != nil {
			return nil, &Error{Kind: KindNotApproved, Msg: fmt.Sprintf("version %d, the approved one, is not kept here", version)}
		}
		doc = snap
	}
	ctx := check.Document(doc, check.Options{Domains: storeDomains{d}, Docs: d.docsAt(f.Path)}).Context
	src := bp.Proposal{SourceTeam: h.dir.Name, SourceID: strings.ToLower(f.Doc.KalkaID()), SourceVersion: version, SourcePlan: plan}
	lines := []ProposeLine{}
	for _, fn := range doc.ForNodes() {
		line := ProposeLine{Node: fn.Ref}
		node, amb := ctx.LookupNode(fn.Ref)
		if amb != nil {
			line.Skipped = "the name needs its team (D022)"
			lines = append(lines, line)
			continue
		}
		if node == nil {
			// A new node: a request to found it (6.21).
			fd, err := d.foundingOf(fn.Ref, ctx, h, f)
			if err != nil {
				line.Skipped = err.Error()
				lines = append(lines, line)
				continue
			}
			line.Domain = fd.target
			if only != "" && line.Domain != only {
				continue
			}
			p := src
			p.Target, p.Found = fd.target, fd.parent
			p.Items, p.Re = newItems(doc.ProposalItems(fn.Ref, nil), fd.log.doc.FileProposals(), src.SourceID, fd.target, "")
			lines = append(lines, d.writeProposal(fd.log, p, line, f.Path))
			continue
		}
		team, name := node.Team(), node.DomainName()
		if t, _, ok := bp.ParseNode(fn.Ref); ok && t != "" {
			team = t
		}
		line.Domain = team + "/" + name
		if only != "" && line.Domain != only {
			continue
		}
		t, err := d.domainTargetOf(team, name)
		if err != nil {
			line.Skipped = err.Error()
			lines = append(lines, line)
			continue
		}
		p := src
		p.Target = name
		p.Items, p.Re = newItems(doc.ProposalItems(fn.Ref, node), t.doc.FileProposals(), src.SourceID, name, name)
		lines = append(lines, d.writeProposal(t, p, line, f.Path))
	}
	return lines, nil
}

// writeProposal appends the proposal p to the log of t, and says so in line.
func (d *Node) writeProposal(t *domainTarget, p bp.Proposal, line ProposeLine, from string) ProposeLine {
	if len(p.Items) == 0 {
		line.Skipped = "nothing new since the last proposal"
		return line
	}
	e, err := d.addDomainEntry(t, nil, func(doc *bp.Document) (*bp.Entry, error) {
		return bp.NewProposal(doc, addr.Canonical(d.self.Email), d.now(), p, d.signerIn(t.h))
	})
	if err != nil {
		line.Skipped = err.Error()
		return line
	}
	line.Proposal, line.Items, line.Re = e.ID, len(p.Items), p.Re
	if p.Found != "" {
		line.Founding = true
	}
	d.logf("proposed %d items of %s to %s", len(p.Items), d.rel(from), line.Domain)
	return line
}

// newItems are the items still to propose from source, given the
// domain's proposals: an item unchanged since a closed proposal is not
// proposed again; an adopted item that changed becomes a change of what
// it was adopted as, based on the version that stamped it. re is the
// source's open proposal the new batch supersedes; when the open one
// already holds exactly these items, nothing is proposed.
func newItems(items []bp.ProposalItem, states []bp.ProposalState, source, target, node string) ([]bp.ProposalItem, string) {
	type closed struct {
		hash    string
		adopted bp.DecisionItem
		stamped int64
	}
	last := map[string]closed{}
	var open *bp.ProposalState
	for i, s := range states {
		if s.Proposal.Direct || s.Proposal.SourceID != source || s.Proposal.Target != target {
			continue
		}
		if s.Open() {
			open = &states[i]
			continue
		}
		if s.Decision == nil {
			continue // superseded
		}
		for _, it := range s.Proposal.Items {
			last[it.Name] = closed{it.Hash, s.Decision.Item(it.Name), s.Stamped}
		}
	}
	var out []bp.ProposalItem
	for _, it := range items {
		c, ok := last[it.Name]
		switch {
		case ok && c.hash == it.Hash:
			continue
		case ok && c.adopted.Adopted && c.stamped > 0 && it.Kind == bp.ItemInvariant && it.Case == bp.CaseNew:
			// Adopted as node#As in vN: now a change of it.
			ref := node + "#" + c.adopted.As
			it.Text = strings.Replace(it.Text, "invariant "+it.Name+":", "invariant "+ref+":", 1)
			it.Name, it.Case, it.Base, it.Hash = ref, bp.CaseChange, c.stamped, bp.ItemHash(it.Text)
		case ok && c.adopted.Adopted && c.stamped > 0 && it.Kind == bp.ItemTerm:
			it.Case, it.Base = bp.CaseChange, c.stamped
		}
		out = append(out, it)
	}
	re := ""
	if open != nil {
		if sameItems(open.Proposal.Items, out) {
			return nil, ""
		}
		re = open.ID
	}
	return out, re
}

func sameItems(a, b []bp.ProposalItem) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i].Name != b[i].Name || a[i].Hash != b[i].Hash {
			return false
		}
	}
	return true
}

// ProposeResult is a direct proposal written.
type ProposeResult struct {
	Path     string `json:"path"`
	Domain   string `json:"domain"`
	Proposal string `json:"proposal"`
	Items    int    `json:"items"`
}

var blockOpenRe = regexp.MustCompile("^```(invariants|glossary) v2\\s*$")

// Propose files a direct proposal on the domain document at path (spec
// 6.21): text holds invariants and glossary blocks in the for block
// syntax; a block without for is for this domain. Any member of the
// domain's team may file one.
func (d *Node) Propose(path, text string) (ProposeResult, error) {
	var res ProposeResult
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return res, err
	}
	if !f.Doc.IsDomain() || f.Doc.DomainName() == "" {
		return res, fmt.Errorf("%s is not a domain document", d.rel(f.Path))
	}
	name := f.Doc.DomainName()
	t, err := d.domainTargetOf(f.Doc.Team(), name)
	if err != nil {
		return res, err
	}
	// Each block is for this node unless it says so.
	var b strings.Builder
	ls := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, l := range ls {
		b.WriteString(l + "\n")
		if blockOpenRe.MatchString(strings.TrimSpace(l)) && (i+1 >= len(ls) || !strings.HasPrefix(strings.TrimSpace(ls[i+1]), "for ")) {
			b.WriteString("for " + name + "\n")
		}
	}
	src, err := bp.Parse([]byte("# Proposal\n\n" + b.String()))
	if err != nil {
		return res, err
	}
	for _, p := range src.Problems() {
		if p.Severity == bp.Error && p.Rule[0] == 'S' {
			return res, &Error{Kind: KindFormat, Msg: fmt.Sprintf("line %d: %s", p.Line-2, p.Message)}
		}
	}
	var items []bp.ProposalItem
	for _, fn := range src.ForNodes() {
		if ft, fname, ok := bp.ParseNode(fn.Ref); !ok || fname != name || (ft != "" && ft != t.h.dir.Name) {
			return res, &Error{Kind: KindFormat, Msg: fmt.Sprintf("for %s: a direct proposal is for %s, the document it is filed on", fn.Ref, name)}
		}
		items = append(items, src.ProposalItems(fn.Ref, t.doc)...)
	}
	if len(items) == 0 {
		return res, &Error{Kind: KindNothingProposed, Msg: "no items: write invariants or glossary blocks with new or changed items, or retires lines; a remark without items is a comment"}
	}
	p := bp.Proposal{Target: name, Direct: true, Items: items}
	e, err := d.addDomainEntry(t, nil, func(doc *bp.Document) (*bp.Entry, error) {
		return bp.NewProposal(doc, addr.Canonical(d.self.Email), d.now(), p, d.signerIn(t.h))
	})
	if err != nil {
		return res, err
	}
	return ProposeResult{Path: t.path, Domain: t.h.dir.Name + "/" + name, Proposal: e.ID, Items: len(items)}, nil
}

// AdoptRequest is the owner's answer to a proposal: the items adopted,
// each with the id it gets (empty: the next free one; a term keeps its
// name), and those declined with an optional reason. Items named in
// neither are declined. All adopts every item not declined.
type AdoptRequest struct {
	Path     string            `json:"path"`
	Proposal string            `json:"proposal"`
	Adopt    map[string]string `json:"adopt,omitempty"`
	Decline  map[string]string `json:"decline,omitempty"`
	All      bool              `json:"all,omitempty"`
}

// AdoptResult is the decision written.
type AdoptResult struct {
	Path     string            `json:"path"`
	Decision string            `json:"decision"`
	Outcome  string            `json:"outcome"`
	Adopted  map[string]string `json:"adopted"`
	Declined []string          `json:"declined"`
	// Stale names change items whose target changed since their base.
	Stale []string `json:"stale,omitempty"`
}

// Adopt writes the domain owner's decision on a proposal and merges the
// adopted items into the body as unreleased edits (spec 6.21).
func (d *Node) Adopt(req AdoptRequest) (AdoptResult, error) {
	var res AdoptResult
	f, err := d.Store.Load(d.resolve(req.Path))
	if err != nil {
		return res, err
	}
	if !f.Doc.IsDomain() {
		return res, fmt.Errorf("%s is not a domain document", d.rel(f.Path))
	}
	t, err := d.domainTargetOf(f.Doc.Team(), f.Doc.DomainName())
	if err != nil {
		return res, err
	}
	ch := merge.Releases(entriesOf(t.doc), t.doc.KalkaID(), t.h.team())
	head, ok := ch.Head()
	if !ok {
		return res, errors.New("the domain document has no release yet")
	}
	if releaser, _ := nextReleaser(ch, t.doc.Owner()); !bp.SameEmail(releaser, d.self.Email) || !bp.SameEmail(head.Release.Owner, d.self.Email) {
		return res, &Error{Kind: KindNotOwner, Msg: fmt.Sprintf("only %s, the domain's owner, decides on proposals", head.Release.Owner)}
	}
	var st *bp.ProposalState
	states := t.doc.FileProposals()
	for i := range states {
		if strings.HasPrefix(states[i].ID, strings.ToLower(req.Proposal)) && req.Proposal != "" {
			if st != nil {
				return res, fmt.Errorf("%s names several proposals; give more of the id", req.Proposal)
			}
			st = &states[i]
		}
	}
	switch {
	case st == nil:
		return res, fmt.Errorf("no proposal %s on %s", req.Proposal, d.rel(t.path))
	case st.Decision != nil:
		return res, &Error{Kind: KindAlreadyDecided, Msg: fmt.Sprintf("the proposal %s was decided already (%s)", short(st.ID), st.Outcome())}
	case st.Superseded != "":
		return res, &Error{Kind: KindAlreadyDecided, Msg: fmt.Sprintf("the proposal %s was superseded by %s; decide that one", short(st.ID), short(st.Superseded))}
	}
	known := map[string]bool{}
	for _, it := range st.Proposal.Items {
		known[it.Name] = true
	}
	for n := range req.Adopt {
		if !known[n] {
			return res, fmt.Errorf("the proposal has no item %s", n)
		}
	}
	for n := range req.Decline {
		if !known[n] {
			return res, fmt.Errorf("the proposal has no item %s", n)
		}
	}
	dec := bp.Decision{Re: st.ID, On: head.Release.Version}
	used := map[string]bool{}
	for _, v := range t.doc.Invariants() {
		used[v.ID] = true
	}
	res.Adopted, res.Declined = map[string]string{}, []string{}
	var adopted []bp.ProposalItem
	for _, it := range st.Proposal.Items {
		as, named := req.Adopt[it.Name]
		_, declined := req.Decline[it.Name]
		if declined || (!named && !req.All) {
			dec.Items = append(dec.Items, bp.DecisionItem{Name: it.Name, Reason: req.Decline[it.Name]})
			res.Declined = append(res.Declined, it.Name)
			continue
		}
		as, err = adoptedID(t.doc, it, as, used)
		if err != nil {
			return res, err
		}
		used[as] = true
		dec.Items = append(dec.Items, bp.DecisionItem{Name: it.Name, Adopted: true, As: as})
		res.Adopted[it.Name] = as
		it.Name = as
		adopted = append(adopted, it)
		if it.Case == bp.CaseChange && it.Base > 0 && it.Base < head.Release.Version {
			res.Stale = append(res.Stale, fmt.Sprintf("%s changed since v%d", as, it.Base))
		}
	}
	e, err := d.addDomainEntry(t, func(raw []byte) ([]byte, error) { return mergeItems(raw, adopted) }, func(doc *bp.Document) (*bp.Entry, error) {
		return bp.NewDecision(doc, addr.Canonical(d.self.Email), d.now(), dec, d.signerIn(t.h))
	})
	if err != nil {
		return res, err
	}
	res.Path, res.Decision = t.path, e.ID
	res.Outcome = bp.ProposalState{Proposal: st.Proposal, Decision: &dec}.Outcome()
	d.logf("decided %s on %s: %s", short(st.ID), d.rel(t.path), res.Outcome)
	return res, nil
}

// AdoptFrom is the domain owner's start (spec 6.21): an approved
// blueprint held here that was not proposed gets its proposal to this
// domain and the owner's decision together.
func (d *Node) AdoptFrom(req AdoptRequest, blueprint string) (AdoptResult, error) {
	f, err := d.Store.Load(d.resolve(req.Path))
	if err != nil {
		return AdoptResult{}, err
	}
	if !f.Doc.IsDomain() {
		return AdoptResult{}, fmt.Errorf("%s is not a domain document", d.rel(f.Path))
	}
	b, err := d.Store.Find(blueprint)
	if err != nil || b == nil {
		if b, err = d.Store.Load(d.resolve(blueprint)); err != nil {
			return AdoptResult{}, fmt.Errorf("no blueprint %s is held here", blueprint)
		}
	}
	lines, err := d.proposeFrom(b.Path, false, f.Doc.Team()+"/"+f.Doc.DomainName())
	if err != nil {
		return AdoptResult{}, err
	}
	for _, l := range lines {
		if l.Proposal != "" {
			req.Proposal = l.Proposal
			return d.Adopt(req)
		}
		if l.Skipped != "" {
			return AdoptResult{}, &Error{Kind: KindNothingProposed, Msg: fmt.Sprintf("nothing to adopt from %s for %s: %s", d.rel(b.Path), l.Node, l.Skipped)}
		}
	}
	return AdoptResult{}, &Error{Kind: KindNothingProposed, Msg: fmt.Sprintf("%s has no for block for %s", d.rel(b.Path), f.Doc.DomainName())}
}

// ResolveDomain is the path of a domain document named by a file path,
// <team>/<domain>, or a domain name held once.
func (d *Node) ResolveDomain(arg string) (string, error) {
	if f, err := d.Store.Load(d.resolve(arg)); err == nil && f.Doc.IsDomain() {
		return f.Path, nil
	}
	team, domain, _ := strings.Cut(arg, "/")
	if domain == "" {
		team, domain = "", arg
	}
	var found []string
	for _, in := range d.Store.List() {
		if in.Domain != domain || in.Duplicate || (team != "" && in.Team != team) || in.Team == "" {
			continue
		}
		found = append(found, in.Path)
	}
	switch len(found) {
	case 0:
		return "", &Error{Kind: KindDomainNotHeld, Msg: fmt.Sprintf("no document of domain %s is held here", arg)}
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("several teams hold a domain %s; write it <team>/%s", domain, domain)
}

var idPatternRe = regexp.MustCompile(`^([A-Za-z_-]*?)([0-9]+)$`)

// adoptedID is the id an adopted item gets: a term keeps its name; a
// changed or retired invariant keeps the domain's id; a new invariant
// gets the one asked, or the next free one in the domain's pattern.
func adoptedID(dom *bp.Document, it bp.ProposalItem, asked string, used map[string]bool) (string, error) {
	if it.Kind == bp.ItemTerm {
		if it.Case == bp.CaseNew {
			for _, t := range dom.Glossary() {
				if bp.PhraseKey(t.Term) == bp.PhraseKey(it.Name) {
					return "", &Error{Kind: KindAdoptConflict, Msg: fmt.Sprintf("%s already defines %s; adopt it as a change, or decline it", dom.DomainName(), it.Name)}
				}
			}
		}
		return it.Name, nil
	}
	if it.Case != bp.CaseNew {
		r, ok := bp.ParseInvRef(it.Name)
		if !ok || r.Domain != dom.DomainName() {
			return "", fmt.Errorf("%s names no item of %s", it.Name, dom.DomainName())
		}
		if dom.Invariant(r.ID) == nil {
			return "", &Error{Kind: KindAdoptConflict, Msg: fmt.Sprintf("%s has no invariant %s any more", dom.DomainName(), r.ID)}
		}
		return r.ID, nil
	}
	if asked != "" {
		if used[asked] {
			return "", &Error{Kind: KindAdoptConflict, Msg: fmt.Sprintf("%s already has an invariant %s; give another id", dom.DomainName(), asked)}
		}
		return asked, nil
	}
	return NextID(dom, used), nil
}

// NextID is the next free invariant id in the domain's pattern: the
// prefix most of its ids share, one past the highest number.
func NextID(dom *bp.Document, used map[string]bool) string {
	count := map[string]int{}
	high := map[string]int{}
	for _, v := range dom.Invariants() {
		if m := idPatternRe.FindStringSubmatch(v.ID); m != nil {
			n, _ := strconv.Atoi(m[2])
			count[m[1]]++
			high[m[1]] = max(high[m[1]], n)
		}
	}
	prefix := "I"
	best := 0
	var ps []string
	for p := range count {
		ps = append(ps, p)
	}
	sort.Strings(ps)
	for _, p := range ps {
		if count[p] > best {
			prefix, best = p, count[p]
		}
	}
	for n := high[prefix] + 1; ; n++ {
		if id := prefix + strconv.Itoa(n); !used[id] {
			return id
		}
	}
}

// mergeItems writes adopted items into the plan part of a domain
// document: a new item at the end of the last block of its kind (or a new
// block), a change in place of the item it changes, a retire removes it.
func mergeItems(raw []byte, items []bp.ProposalItem) ([]byte, error) {
	s := strings.ReplaceAll(string(raw), "\r\n", "\n")
	plan, log := s, ""
	if i := strings.Index(s, "\n## Review log"); i >= 0 {
		plan, log = s[:i+1], s[i+1:]
	}
	lines := strings.Split(plan, "\n")
	for _, it := range items {
		block := "invariants"
		header := "invariant " + it.Name + ":"
		if it.Kind == bp.ItemTerm {
			block = "glossary"
			header = "term " + it.Name + ":"
		}
		text := it.Text
		if it.Kind == bp.ItemInvariant && it.Case != bp.CaseRetire {
			// The item in the domain's own name: invariant L8: …
			if _, rest, ok := strings.Cut(text, ":"); ok {
				text = "invariant " + it.Name + ":" + rest
			}
		}
		start, end := findItem(lines, block, header, it.Kind == bp.ItemTerm)
		switch it.Case {
		case bp.CaseRetire:
			if start >= 0 {
				lines = slices.Delete(lines, start, end)
			}
		case bp.CaseChange:
			if start >= 0 {
				lines = slices.Replace(lines, start, end, strings.Split(text, "\n")...)
				continue
			}
			fallthrough
		default:
			lines = insertItem(lines, block, strings.Split(text, "\n"))
		}
	}
	return []byte(strings.Join(lines, "\n") + log), nil
}

// findItem is the line range of an item in a block of kind block: its
// header and the indented lines below it.
func findItem(lines []string, block, header string, term bool) (int, int) {
	in := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```"+block):
			in = true
		case t == "```":
			in = false
		case in && (strings.HasPrefix(t, header) || term && strings.EqualFold(t[:min(len(t), len(header))], header)):
			end := i + 1
			for end < len(lines) && strings.HasPrefix(lines[end], " ") && strings.TrimSpace(lines[end]) != "" {
				end++
			}
			return i, end
		}
	}
	return -1, -1
}

// insertItem adds item lines at the end of the last block of kind block,
// or in a new block at the end of the plan.
func insertItem(lines []string, block string, item []string) []string {
	last := -1
	in := false
	for i, l := range lines {
		t := strings.TrimSpace(l)
		switch {
		case strings.HasPrefix(t, "```"+block):
			in = true
		case in && t == "```":
			in, last = false, i
		}
	}
	if last >= 0 {
		return slices.Insert(lines, last, item...)
	}
	end := len(lines)
	for end > 0 && strings.TrimSpace(lines[end-1]) == "" {
		end--
	}
	add := append([]string{"", "```" + block + " v2"}, item...)
	add = append(add, "```", "")
	return slices.Insert(lines[:end], end, add...)
}

// openProposals says why a domain may not move: a proposal still open,
// or adopted items not released yet; "" when every one is resolved.
func openProposals(doc *bp.Document) string {
	var open, unreleased []string
	for _, s := range doc.FileProposals() {
		switch {
		case s.Open():
			open = append(open, short(s.ID))
		case !s.Resolved():
			unreleased = append(unreleased, short(s.ID))
		}
	}
	switch {
	case len(open) > 0:
		return fmt.Sprintf("decide %s first (`kalka adopt`)", strings.Join(open, ", "))
	case len(unreleased) > 0:
		return fmt.Sprintf("release first: the items adopted in %s are not released yet", strings.Join(unreleased, ", "))
	}
	return ""
}
