package core

// Founding a subdomain (spec 6.21): a for block naming a node that does
// not exist yet makes its batch a request to found it, decided by the
// owners of the team the node would live in. The request lives in a log
// that team replicates: the blueprint's own when the target is the
// blueprint's team, else the parent's when the parent lives there.
// Accepting creates the domain document unpublished, in the acceptor's
// Personal folder, with its id, parent pin, items and its own decision.

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/golbinski/kalka/internal/addr"
	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/name"
	"github.com/golbinski/kalka/internal/store"
)

// founding is where a request to found a node goes.
type founding struct {
	target string // <team>/<domain>
	parent string // the parent version, a pin
	log    *domainTarget
}

// foundingOf resolves a for block's new node: its team (the prefix, or
// the blueprint's own), its parent on the knowledge path, and the log
// that carries the request.
func (d *Node) foundingOf(ref string, ctx check.DomainContext, h *held, bpf *store.File) (*founding, error) {
	team, node, ok := bp.ParseNode(ref)
	if !ok {
		return nil, fmt.Errorf("%s is not a domain node name", ref)
	}
	if team == "" {
		team = h.dir.Name
	}
	i := strings.LastIndex(node, ".")
	if i <= 0 {
		return nil, fmt.Errorf("%s is a new root: a root domain is made by hand, not founded", node)
	}
	parent, amb := ctx.LookupNode(node[:i])
	if amb != nil || parent == nil {
		return nil, fmt.Errorf("the parent %s is not on the domain path", node[:i])
	}
	fd := &founding{target: team + "/" + node, parent: fmt.Sprintf("%s/%s@v%d", parent.Team(), parent.DomainName(), parent.DomainVersion())}
	if d.teamHoldsDomain(team, node) {
		return nil, &Error{Kind: KindDomainExists, Msg: fmt.Sprintf("%s already holds a document for %s", team, node)}
	}
	switch {
	case team == h.dir.Name:
		fd.log = &domainTarget{h: h, path: bpf.Path, doc: bpf.Doc}
	case parent.Team() == team:
		t, err := d.domainTargetOf(team, parent.DomainName())
		if err != nil {
			return nil, err
		}
		fd.log = t
	default:
		return nil, &Error{Kind: KindFoundingUnreachable, Msg: fmt.Sprintf("%s can't see this request: neither this blueprint nor %s lives in %s; propose it from a blueprint in %s", team, parent.DomainName(), team, team)}
	}
	return fd, nil
}

// teamHoldsDomain reports whether team, held here, has a document of
// domain.
func (d *Node) teamHoldsDomain(team, domain string) bool {
	h, err := d.heldTeamNamed(team)
	return err == nil && d.domainHolder(h, domain, "") != ""
}

// foundingCheck refuses an approval whose for blocks name a new node no
// log of the target team can carry (founding-unreachable).
func (d *Node) foundingCheck(path string, doc *bp.Document) error {
	h, err := d.heldAt(path)
	if err != nil {
		return nil
	}
	ctx := check.Document(doc, check.Options{Domains: storeDomains{d}, Docs: d.docsAt(path)}).Context
	f := &store.File{Path: path, Doc: doc}
	for _, fn := range doc.ForNodes() {
		if n, amb := ctx.LookupNode(fn.Ref); n != nil || amb != nil {
			continue
		}
		if _, err := d.foundingOf(fn.Ref, ctx, h, f); KindOf(err) == KindFoundingUnreachable {
			return err
		}
	}
	return nil
}

// FoundRequest answers a founding request in the log of the document at
// Path: accepted, with the ids its new invariants get (empty: the next
// free ones), or declined with a reason.
type FoundRequest struct {
	Path    string            `json:"path"`
	Request string            `json:"request"`
	Decline bool              `json:"decline,omitempty"`
	Reason  string            `json:"reason,omitempty"`
	IDs     map[string]string `json:"ids,omitempty"`
}

// FoundResult is the answer written, and the new document when accepted.
type FoundResult struct {
	Decision string `json:"decision"`
	Domain   string `json:"domain"`
	// Path is the new, unpublished domain document; publish it to Team.
	Path string `json:"path,omitempty"`
	ID   string `json:"kalka_id,omitempty"`
	Team string `json:"team"`
}

// Found answers a founding request (spec 6.21). Any owner of the target
// team answers; the first answer in the log settles it.
func (d *Node) Found(req FoundRequest) (FoundResult, error) {
	var res FoundResult
	f, err := d.Store.Load(d.resolve(req.Path))
	if err != nil {
		return res, err
	}
	logH, err := d.heldAt(f.Path)
	if err != nil {
		return res, &Error{Kind: KindNotShared, Msg: fmt.Sprintf("%s is not a team document", d.rel(f.Path))}
	}
	var st *bp.ProposalState
	for _, s := range d.foundings(f.Doc) {
		if req.Request != "" && strings.HasPrefix(s.ID, strings.ToLower(req.Request)) {
			if st != nil {
				return res, fmt.Errorf("%s names several requests; give more of the id", req.Request)
			}
			s := s
			st = &s
		}
	}
	if st == nil {
		return res, fmt.Errorf("no founding request %s on %s", req.Request, d.rel(f.Path))
	}
	if st.Decision != nil {
		return res, &Error{Kind: KindAlreadyDecided, Msg: fmt.Sprintf("the request %s was answered already (%s)", short(st.ID), st.Outcome())}
	}
	if st.Superseded != "" {
		return res, &Error{Kind: KindAlreadyDecided, Msg: fmt.Sprintf("the request %s was superseded by %s; answer that one", short(st.ID), short(st.Superseded))}
	}
	team, node, _ := strings.Cut(st.Proposal.Target, "/")
	res.Domain, res.Team = node, team
	th, err := d.heldByName(team)
	if err != nil {
		return res, &Error{Kind: KindNotMember, Msg: fmt.Sprintf("only an owner of %s answers this request", team)}
	}
	if me, ok := memberOf(th.st, d.self.Email); !ok || !me.Owner {
		return res, &Error{Kind: KindNotTeamOwner, Msg: fmt.Sprintf("only an owner of %s answers this request", team)}
	}
	t := &domainTarget{h: logH, path: f.Path, doc: f.Doc}
	dec := bp.Decision{Re: st.ID, Founded: "-"}
	if req.Decline {
		for _, it := range st.Proposal.Items {
			dec.Items = append(dec.Items, bp.DecisionItem{Name: it.Name, Reason: req.Reason})
		}
	} else {
		if d.teamHoldsDomain(team, node) {
			return res, &Error{Kind: KindDomainExists, Msg: fmt.Sprintf("%s already holds a document for %s", team, node)}
		}
		path, id, items, err := d.createFounded(th, st, node, req.IDs)
		if err != nil {
			return res, err
		}
		res.Path, res.ID, dec.Founded, dec.Items = path, id, id, items
	}
	e, err := d.addDomainEntry(t, nil, func(doc *bp.Document) (*bp.Entry, error) {
		return bp.NewDecision(doc, addr.Canonical(d.self.Email), d.now(), dec, d.signerIn(logH))
	})
	if err != nil {
		return res, err
	}
	res.Decision = e.ID
	d.logf("answered the request to found %s: %s", st.Proposal.Target, bp.ProposalState{Proposal: st.Proposal, Decision: &dec}.Outcome())
	return res, nil
}

// createFounded writes the new domain document into Personal: the id
// named in the answer, the parent pin, the items, the acceptor as owner,
// and its own proposal and decision, which its first release stamps.
func (d *Node) createFounded(th *held, st *bp.ProposalState, node string, ids map[string]string) (string, string, []bp.DecisionItem, error) {
	id := newUUID()
	me := addr.Canonical(d.self.Email)
	head := strings.Join([]string{"---",
		bp.KeyKind + ": domain",
		name.FrontmatterID + ": " + id,
		bp.KeyDomain + ": " + node,
		bp.KeyParent + ": " + st.Proposal.Found,
		bp.KeyTeam + ": " + th.dir.Name,
		name.FrontmatterOwner + ": " + me,
		"---", "", "# " + node, "", ""}, "\n")
	empty, err := bp.Parse([]byte(head))
	if err != nil {
		return "", "", nil, err
	}
	used := map[string]bool{}
	var adopted []bp.ProposalItem
	var items []bp.DecisionItem
	for _, it := range st.Proposal.Items {
		if it.Case != bp.CaseNew {
			items = append(items, bp.DecisionItem{Name: it.Name, Reason: "a new node has nothing to change"})
			continue
		}
		as, err := adoptedID(empty, it, ids[it.Name], used)
		if err != nil {
			return "", "", nil, err
		}
		if it.Kind == bp.ItemInvariant && ids[it.Name] == "" {
			as = it.Name // a new node keeps the plan's ids
			if used[as] {
				as = NextID(empty, used)
			}
		}
		used[as] = true
		items = append(items, bp.DecisionItem{Name: it.Name, Adopted: true, As: as})
		it.Name = as
		adopted = append(adopted, it)
	}
	raw, err := mergeItems([]byte(head), adopted)
	if err != nil {
		return "", "", nil, err
	}
	doc, err := bp.Parse(raw)
	if err != nil {
		return "", "", nil, err
	}
	// Its own record: the request as it was, answered.
	p, err := bp.NewProposal(doc, me, d.now(), st.Proposal, d.signerIn(th))
	if err != nil {
		return "", "", nil, err
	}
	if err := doc.AddEntry(p); err != nil {
		return "", "", nil, err
	}
	dec, err := bp.NewDecision(doc, me, d.now(), bp.Decision{Re: p.ID, Founded: id, Items: items}, d.signerIn(th))
	if err != nil {
		return "", "", nil, err
	}
	if err := doc.AddEntry(dec); err != nil {
		return "", "", nil, err
	}
	path, err := d.Store.CreateIn(filepath.Join(d.Store.Dir(), store.PersonalDir), doc, node+"-domain")
	if err != nil {
		return "", "", nil, err
	}
	d.bus.Publish(BusEvent{Type: "folder"})
	return path, id, items, nil
}

// foundings are the founding requests in a team document's log, an
// answer counting only from an owner of the target team.
func (d *Node) foundings(doc *bp.Document) []bp.ProposalState {
	var rel, rest []*bp.Entry
	for _, e := range entriesOf(doc) {
		if e.Kind == bp.KindRelease {
			rel = append(rel, e)
		} else {
			rest = append(rest, e)
		}
	}
	founder := func(target, email string) bool {
		team, _, _ := strings.Cut(target, "/")
		th, err := d.heldTeamNamed(team)
		if err != nil {
			return false
		}
		m, ok := memberOf(th.st, email)
		return ok && m.Owner
	}
	var out []bp.ProposalState
	for _, s := range bp.ProposalsWith(rel, rest, founder) {
		if s.Proposal.Found != "" {
			out = append(out, s)
		}
	}
	return out
}

// heldTeamNamed is a held team by name, whether or not the local user is
// a member of it.
func (d *Node) heldTeamNamed(team string) (*held, error) {
	for _, t := range d.teamDirs() {
		if t.Name == team {
			return d.heldTeam(t.Team)
		}
	}
	return nil, fmt.Errorf("%s is not held here", team)
}

// foundingViews are the document's founding requests for the view.
func (d *Node) foundingViews(doc *bp.Document) []FoundingView {
	var out []FoundingView
	for _, s := range d.foundings(doc) {
		if s.Decision != nil && strings.EqualFold(s.Decision.Founded, doc.KalkaID()) {
			continue // the new document's own record
		}
		v := FoundingView{ProposalView: ProposalView{ProposalState: s, Outcome: s.Outcome(), Open: s.Open()}}
		if id := s.Proposal.SourceID; id != "" {
			if f, err := d.Store.Find(id); err == nil && f != nil {
				v.SourceRel, v.SourceTitle = d.rel(f.Path), f.Doc.Title()
			}
		}
		if v.Open {
			team, _, _ := strings.Cut(s.Proposal.Target, "/")
			if th, err := d.heldTeamNamed(team); err == nil {
				m, ok := memberOf(th.st, d.self.Email)
				v.CanAnswer = ok && m.Owner
			}
		}
		out = append(out, v)
	}
	return out
}
