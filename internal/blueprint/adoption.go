package blueprint

// Adoption (spec 6.21): what a blueprint does to a domain, in its for
// blocks, reaches the domain as a proposal entry in the domain's review
// log; the domain owner answers it once with a decision entry, and the
// release that incorporates the decision stamps the adopted items.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Entry kinds of adoption (spec 6.5).
const (
	KindProposal = "proposal"
	KindDecision = "decision"
)

// Item kinds and cases.
const (
	ItemInvariant = "invariant"
	ItemTerm      = "term"
	CaseNew       = "new"
	CaseChange    = "change"
	CaseRetire    = "retire"
)

// ProposalItem is one item of a proposal: its kind, its name in the
// source (N1, library.loans#L3, renewal), the case, the base version a
// change was written against, the hash of its normalized text, and the
// text itself in the language's syntax.
type ProposalItem struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Case string `json:"case"`
	Base int64  `json:"base,omitempty"`
	Hash string `json:"hash"`
	Text string `json:"text"`
}

// Proposal is a proposal entry's body:
//
//	proposal · target:library.loans · source:team-lending/<id>@v3 · plan:<64 hex>
//	re: <32 hex>
//	item · invariant · N1 · new · hash:<16 hex>
//	    invariant N1: Online and desk renewals give the same due date
//	      verified-by gh:test/renew_test.py#L10
//
// A direct proposal says source:direct and has no plan.
type Proposal struct {
	Target        string `json:"target"`
	Direct        bool   `json:"direct,omitempty"`
	SourceTeam    string `json:"source_team,omitempty"`
	SourceID      string `json:"source_id,omitempty"`
	SourceVersion int64  `json:"source_version,omitempty"`
	SourcePlan    string `json:"source_plan,omitempty"`
	Re            string `json:"re,omitempty"`
	// Found is set on a request to found the new node Target
	// (<team>/<domain>): the parent version it extends, as a pin.
	Found string         `json:"found,omitempty"`
	Items []ProposalItem `json:"items"`
}

var (
	proposalHeadRe = regexp.MustCompile(`^proposal · target:(\S+) · source:(?:direct|([a-z0-9][a-z0-9-]{0,62})/([0-9a-f-]{1,64})@v([1-9][0-9]{0,17}) · plan:([0-9a-f]{64}))$`)
	itemRe         = regexp.MustCompile(`^item · (invariant|term) · (\S.*?) · (new|change|retire)(?: · base:v([1-9][0-9]{0,17}))? · hash:([0-9a-f]{16})$`)
	reRe           = regexp.MustCompile(`^re: ([0-9a-f]{32})$`)
	foundRe        = regexp.MustCompile(`^found: (\S+@v[1-9][0-9]{0,17})$`)
)

// Body is the entry text of the proposal.
func (p Proposal) Body() string {
	var b strings.Builder
	if p.Direct {
		fmt.Fprintf(&b, "proposal · target:%s · source:direct", p.Target)
	} else {
		fmt.Fprintf(&b, "proposal · target:%s · source:%s/%s@v%d · plan:%s", p.Target, p.SourceTeam, p.SourceID, p.SourceVersion, p.SourcePlan)
	}
	if p.Re != "" {
		b.WriteString("\nre: " + p.Re)
	}
	if p.Found != "" {
		b.WriteString("\nfound: " + p.Found)
	}
	for _, it := range p.Items {
		fmt.Fprintf(&b, "\nitem · %s · %s · %s", it.Kind, it.Name, it.Case)
		if it.Base > 0 {
			fmt.Fprintf(&b, " · base:v%d", it.Base)
		}
		fmt.Fprintf(&b, " · hash:%s", it.Hash)
		for _, l := range strings.Split(it.Text, "\n") {
			b.WriteString("\n    " + l)
		}
	}
	return b.String()
}

// Proposal reads a proposal entry; ok is false for another kind or a body
// that does not parse.
func (e *Entry) Proposal() (Proposal, bool) {
	if e == nil || e.Kind != KindProposal {
		return Proposal{}, false
	}
	lines := strings.Split(Normalize(e.Body), "\n")
	m := proposalHeadRe.FindStringSubmatch(lines[0])
	if m == nil {
		return Proposal{}, false
	}
	p := Proposal{Target: m[1], Direct: m[2] == ""}
	if !p.Direct {
		p.SourceTeam, p.SourceID, p.SourcePlan = m[2], strings.ToLower(m[3]), m[5]
		p.SourceVersion, _ = strconv.ParseInt(m[4], 10, 64)
	}
	rest := lines[1:]
	if len(rest) > 0 {
		if r := reRe.FindStringSubmatch(rest[0]); r != nil {
			p.Re, rest = r[1], rest[1:]
		}
	}
	if len(rest) > 0 {
		if r := foundRe.FindStringSubmatch(rest[0]); r != nil {
			p.Found, rest = r[1], rest[1:]
		}
	}
	for _, l := range rest {
		if t, ok := strings.CutPrefix(l, "    "); ok && len(p.Items) > 0 {
			it := &p.Items[len(p.Items)-1]
			if it.Text != "" {
				it.Text += "\n"
			}
			it.Text += t
			continue
		}
		im := itemRe.FindStringSubmatch(l)
		if im == nil {
			return Proposal{}, false
		}
		base, _ := strconv.ParseInt(im[4], 10, 64)
		p.Items = append(p.Items, ProposalItem{Kind: im[1], Name: im[2], Case: im[3], Base: base, Hash: im[5]})
	}
	if len(p.Items) == 0 {
		return Proposal{}, false
	}
	return p, true
}

// DecisionItem is the answer to one item: adopted as an id (a term keeps
// its name), or declined with an optional reason.
type DecisionItem struct {
	Name    string `json:"name"`
	Adopted bool   `json:"adopted"`
	As      string `json:"as,omitempty"`
	Reason  string `json:"reason,omitempty"`
}

// Decision is a decision entry's body, the one answer that closes a
// proposal; On is the domain version it was written against, whose
// release names the owner who may write it:
//
//	decision · re:<32 hex> · on:v4
//	adopted · N1 · as:L8
//	declined · library.loans#L5 · the desk still phones
type Decision struct {
	Re string `json:"re"`
	On int64  `json:"on,omitempty"`
	// Founded answers a founding request (6.21): the new document's
	// kalka_id, or "-" when the request was declined. Such a decision
	// cites no version: a team owner of the target team writes it.
	Founded string         `json:"founded,omitempty"`
	Items   []DecisionItem `json:"items"`
}

var (
	decisionHeadRe = regexp.MustCompile(`^decision · re:([0-9a-f]{32}) · (?:on:v([1-9][0-9]{0,17})|founded:([0-9a-f-]{1,64}|-))$`)
	adoptedRe      = regexp.MustCompile(`^adopted · (\S.*?) · as:(\S.*)$`)
	declinedRe     = regexp.MustCompile(`^declined · (\S.*?)(?: · (.+))?$`)
)

// Body is the entry text of the decision.
func (d Decision) Body() string {
	var b strings.Builder
	if d.Founded != "" {
		fmt.Fprintf(&b, "decision · re:%s · founded:%s", d.Re, d.Founded)
	} else {
		fmt.Fprintf(&b, "decision · re:%s · on:v%d", d.Re, d.On)
	}
	for _, it := range d.Items {
		if it.Adopted {
			fmt.Fprintf(&b, "\nadopted · %s · as:%s", it.Name, it.As)
		} else if r := strings.Join(strings.Fields(it.Reason), " "); r != "" {
			fmt.Fprintf(&b, "\ndeclined · %s · %s", it.Name, r)
		} else {
			fmt.Fprintf(&b, "\ndeclined · %s", it.Name)
		}
	}
	return b.String()
}

// Decision reads a decision entry.
func (e *Entry) Decision() (Decision, bool) {
	if e == nil || e.Kind != KindDecision {
		return Decision{}, false
	}
	lines := strings.Split(Normalize(e.Body), "\n")
	m := decisionHeadRe.FindStringSubmatch(lines[0])
	if m == nil {
		return Decision{}, false
	}
	on, _ := strconv.ParseInt(m[2], 10, 64)
	d := Decision{Re: m[1], On: on, Founded: strings.ToLower(m[3])}
	for _, l := range lines[1:] {
		if a := adoptedRe.FindStringSubmatch(l); a != nil {
			d.Items = append(d.Items, DecisionItem{Name: a[1], Adopted: true, As: a[2]})
		} else if x := declinedRe.FindStringSubmatch(l); x != nil {
			d.Items = append(d.Items, DecisionItem{Name: x[1], Reason: x[2]})
		} else if strings.TrimSpace(l) != "" {
			return Decision{}, false
		}
	}
	return d, true
}

// Item is the answer to the item name, and whether the decision names
// it; an item it does not name counts as declined.
func (d Decision) Item(name string) DecisionItem {
	for _, it := range d.Items {
		if it.Name == name {
			return it
		}
	}
	return DecisionItem{Name: name}
}

// NewProposal builds a signed proposal entry of the domain document d.
func NewProposal(d *Document, author string, at time.Time, p Proposal, sign Signer) (*Entry, error) {
	return newSigned(d, KindProposal, author, at, p.Body(), sign)
}

// NewDecision builds a signed decision entry of the domain document d.
func NewDecision(d *Document, author string, at time.Time, dec Decision, sign Signer) (*Entry, error) {
	return newSigned(d, KindDecision, author, at, dec.Body(), sign)
}

func newSigned(d *Document, kind, author string, at time.Time, body string, sign Signer) (*Entry, error) {
	if d.KalkaID() == "" {
		return nil, fmt.Errorf("a %s needs a kalka_id", kind)
	}
	if !sign.Ok() {
		return nil, fmt.Errorf("a %s must be signed", kind)
	}
	e, err := NewEntry(kind, author, at, "", d.Rev(), body)
	if err != nil {
		return nil, err
	}
	e.Sign(d.KalkaID(), sign)
	return e, nil
}

// ItemHash is the hash of an item's normalized text.
func ItemHash(text string) string {
	s := sha256.Sum256([]byte(Normalize(text)))
	return hex.EncodeToString(s[:])[:16]
}

// invariantText is an invariant in the language's syntax.
func invariantText(v Invariant) string {
	var b strings.Builder
	fmt.Fprintf(&b, "invariant %s: %s", v.ID, v.Statement)
	if v.Why != "" {
		b.WriteString("\n  why " + v.Why)
	}
	for _, x := range v.VerifiedBy {
		b.WriteString("\n  verified-by " + x)
	}
	for _, x := range v.Refines {
		b.WriteString("\n  refines " + x)
	}
	return b.String()
}

// termText is a term in the language's syntax.
func termText(t Term) string {
	var b strings.Builder
	fmt.Fprintf(&b, "term %s: %s", t.Term, t.Definition)
	for _, x := range t.Forms {
		b.WriteString("\n  form " + x)
	}
	for _, x := range t.Aliases {
		b.WriteString("\n  alias " + x)
	}
	for _, x := range t.See {
		b.WriteString("\n  see " + x)
	}
	return b.String()
}

// ProposalItems are the items the blueprint's blocks for the node forRef
// propose, with target the node's document at the version on the path
// (nil for a node that does not exist yet): new and changed invariants
// and terms, and retires. A term the target already defines is a change.
func (d *Document) ProposalItems(forRef string, target *Document) []ProposalItem {
	var out []ProposalItem
	base := int64(0)
	if target != nil {
		base = target.DomainVersion()
	}
	add := func(it ProposalItem) {
		it.Hash = ItemHash(it.Text)
		if it.Case != CaseChange {
			it.Base = 0
		}
		out = append(out, it)
	}
	for _, v := range d.invariants {
		if v.For != forRef {
			continue
		}
		c := CaseNew
		if v.Kind() == ItemChanged {
			c = CaseChange
		}
		add(ProposalItem{Kind: ItemInvariant, Name: v.ID, Case: c, Base: base, Text: invariantText(v)})
	}
	for _, t := range d.glossary {
		if t.For != forRef {
			continue
		}
		c := CaseNew
		if target != nil {
			for _, o := range target.Glossary() {
				if PhraseKey(o.Term) == PhraseKey(t.Term) {
					c = CaseChange
				}
			}
		}
		add(ProposalItem{Kind: ItemTerm, Name: t.Term, Case: c, Base: base, Text: termText(t)})
	}
	for _, r := range d.retires {
		if r.For != forRef {
			continue
		}
		k := ItemInvariant
		if r.Block == GlossaryInfo {
			k = ItemTerm
		}
		add(ProposalItem{Kind: k, Name: r.Ref, Case: CaseRetire, Base: base, Text: "retires " + r.Ref})
	}
	return out
}

// ProposalState is what a domain document's review log says about one
// proposal: its decision when one counts, the version whose release
// incorporated that decision (the stamp), and whether a later proposal
// answering it (re:) superseded it while open.
type ProposalState struct {
	Entry      *Entry    `json:"-"`
	ID         string    `json:"id"`
	Author     string    `json:"author"`
	At         string    `json:"at"`
	Proposal   Proposal  `json:"proposal"`
	Decision   *Decision `json:"decision,omitempty"`
	DecidedBy  string    `json:"decided_by,omitempty"`
	DecisionID string    `json:"decision_id,omitempty"`
	Stamped    int64     `json:"stamped,omitempty"`
	Superseded string    `json:"superseded,omitempty"`
}

// Open reports a proposal neither decided nor superseded.
func (s ProposalState) Open() bool { return s.Decision == nil && s.Superseded == "" }

// Resolved reports a closed proposal whose adopted items are stamped.
func (s ProposalState) Resolved() bool {
	if s.Superseded != "" {
		return true
	}
	if s.Decision == nil {
		return false
	}
	if s.Decision.Founded != "" {
		return true // the new document stamps its items itself
	}
	for _, it := range s.Decision.Items {
		if it.Adopted {
			return s.Stamped > 0
		}
	}
	return true
}

// Outcome is accepted, partial or declined for a decided proposal.
func (s ProposalState) Outcome() string {
	if s.Decision == nil {
		return ""
	}
	switch s.Decision.Founded {
	case "":
	case "-":
		return "declined"
	default:
		return "founded"
	}
	n := 0
	for _, it := range s.Proposal.Items {
		if s.Decision.Item(it.Name).Adopted {
			n++
		}
	}
	switch n {
	case len(s.Proposal.Items):
		return "accepted"
	case 0:
		return "declined"
	}
	return "partial"
}

// ProposalsOf is the one computation of a domain document's proposals
// over entries that count (spec 6.21): the file's, or what the daemon
// kept after dropping void entries. A decision counts when it answers a
// proposal held, cites a release held by version, and its author is the
// owner that release names; the first such decision by time closes the
// proposal. A proposal answered by a later proposal (re:) while open is
// superseded. A decision is stamped by the lowest counting release that
// incorporates it. Pure: the same entries give the same states in any
// order of arrival.
func ProposalsOf(releases, entries []*Entry) []ProposalState {
	return ProposalsWith(releases, entries, nil)
}

// ProposalsWith is ProposalsOf where founder says who may answer a
// founding request (<team>/<domain>): a team owner of the target team. nil (the file's
// view, which knows no team) takes any signed answer.
func ProposalsWith(releases, entries []*Entry, founder func(target, email string) bool) []ProposalState {
	owner := map[int64]string{}
	incorporated := map[string]int64{}
	for _, e := range releases {
		r, ok := e.Release()
		if !ok || r.Deleted {
			continue
		}
		owner[r.Version] = r.Owner
		for _, id := range r.Incorporates {
			if v, ok := incorporated[id]; !ok || r.Version < v {
				incorporated[id] = r.Version
			}
		}
	}
	es := append([]*Entry(nil), entries...)
	sort.Slice(es, func(i, j int) bool { return es[i].Less(es[j]) })
	byID := map[string]*ProposalState{}
	var order []string
	for _, e := range es {
		if p, ok := e.Proposal(); ok && e.Valid() {
			byID[e.ID] = &ProposalState{Entry: e, ID: e.ID, Author: e.Author, At: e.Timestamp, Proposal: p}
			order = append(order, e.ID)
		}
	}
	for _, e := range es {
		d, ok := e.Decision()
		if !ok || !e.Valid() {
			continue
		}
		s := byID[d.Re]
		if s == nil || s.Decision != nil || (s.Proposal.Found != "") != (d.Founded != "") {
			continue
		}
		if d.Founded != "" && founder != nil && !founder(s.Proposal.Target, e.Author) {
			continue
		}
		if d.Founded == "" && (owner[d.On] == "" || !SameEmail(owner[d.On], e.Author)) {
			continue
		}
		dd := d
		s.Decision, s.DecidedBy, s.DecisionID = &dd, e.Author, e.ID
		s.Stamped = incorporated[e.ID]
	}
	for _, id := range order {
		s := byID[id]
		if old := byID[s.Proposal.Re]; old != nil && old.Decision == nil && old.Superseded == "" {
			old.Superseded = id
		}
	}
	out := make([]ProposalState, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out
}

// FileProposals are the proposals as the file says, over its releases.
func (d *Document) FileProposals() []ProposalState {
	rel, rest := d.fileEntries()
	return ProposalsOf(rel, rest)
}

// errAdoptionKind refuses proposal and decision entries written by hand.
var errAdoptionKind = errors.New("proposal and decision entries are written by approving a blueprint, kalka propose and kalka adopt, not by hand")
