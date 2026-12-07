package core

// The kalka_ keys are kalka's (spec 6.2, 6.20): they are set through
// `kalka meta`, *Properties…*, *Track* and *Publish to team*, never by
// hand. A team document's change is released at once; Personal holds
// intent only and is written.

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/merge"
	"github.com/golbinski/kalka/internal/name"
	"github.com/golbinski/kalka/internal/store"
)

// Meta is a change of a document's kalka_ keys. A nil field is left
// as it is.
type Meta struct {
	// Parents: plan parent ids or domain pins; an empty list removes
	// kalka_parent.
	Parents   []string `json:"parents,omitempty"`
	SetParent bool     `json:"set_parent,omitempty"`
	Issue     *string  `json:"issue,omitempty"`
	Reference *string  `json:"reference,omitempty"`
	// Kind and Name are intent for a Personal document only: its kind
	// (blueprint or domain) and a domain draft's own name. On a team
	// document the kind changes only by promotion and a domain is never
	// renamed.
	Kind string  `json:"kind,omitempty"`
	Name *string `json:"name,omitempty"`
}

func (m Meta) empty() bool {
	return !m.SetParent && m.Issue == nil && m.Reference == nil && m.Kind == "" && m.Name == nil
}

// MetaResult reports a change of kalka_ keys.
type MetaResult struct {
	Path string `json:"path"`
	// Version is the release that carries the change, 0 in Personal.
	Version int64    `json:"version,omitempty"`
	Keys    []string `json:"keys"`
}

var (
	uuidLike   = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	domainName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*(\.[a-z0-9][a-z0-9-]*)*$`)
)

// check validates the values and returns them normalized.
func (m Meta) check() (Meta, error) {
	if m.empty() {
		return m, errors.New("nothing to change: name a property")
	}
	out := m
	out.Parents = nil
	for _, p := range m.Parents {
		p = strings.TrimSpace(p)
		if l := strings.ToLower(p); uuidLike.MatchString(l) {
			out.Parents = append(out.Parents, l)
		} else if r, ok := bp.ParseDomainRef(p); ok {
			out.Parents = append(out.Parents, r.String())
		} else {
			return m, fmt.Errorf("%q is neither a parent's kalka_id nor a domain pin <team>/<domain>@v<N>", p)
		}
	}
	if m.Issue != nil && *m.Issue != "" {
		if _, ok := bp.ParseIssue(*m.Issue); !ok {
			return m, fmt.Errorf("%q is not an issue reference <scheme>:<id>", *m.Issue)
		}
	}
	switch m.Kind {
	case "", bp.KindBlueprint, bp.KindDomain:
	default:
		return m, fmt.Errorf("the kind is blueprint or domain, not %q", m.Kind)
	}
	if m.Name != nil && *m.Name != "" && !domainName.MatchString(*m.Name) {
		return m, fmt.Errorf("%q is not a domain name: lower-case letters, digits and dashes, dotted", *m.Name)
	}
	return out, nil
}

// apply writes the change into doc and lists the keys it changed.
func (m Meta) apply(doc *bp.Document) []string {
	before := doc.Frontmatter().KalkaKeys()
	set := func(key, v string) {
		if v == "" {
			doc.DeleteFrontmatter(key)
		} else {
			doc.SetFrontmatter(key, v)
		}
	}
	if m.Kind != "" {
		set(bp.KeyKind, m.Kind)
	}
	if m.Name != nil {
		set(bp.KeyDomain, *m.Name)
	}
	if m.SetParent {
		switch len(m.Parents) {
		case 0:
			set(bp.KeyParent, "")
		case 1:
			set(bp.KeyParent, m.Parents[0])
		default:
			set(bp.KeyParent, "["+strings.Join(m.Parents, ", ")+"]")
		}
	}
	if m.Issue != nil {
		set(bp.KeyIssue, *m.Issue)
	}
	if m.Reference != nil {
		set(bp.ReferenceKey, *m.Reference)
	}
	after := doc.Frontmatter().KalkaKeys()
	var keys []string
	for _, k := range []string{bp.KeyKind, bp.KeyDomain, bp.KeyParent, bp.KeyIssue, bp.ReferenceKey} {
		if before[k] != after[k] {
			keys = append(keys, k)
		}
	}
	return keys
}

// SetMeta changes the kalka_ keys of the document at path (`kalka meta`,
// *Properties…*). A team document's change is released at once, by its
// owner; a Personal document is written.
func (d *Node) SetMeta(path string, m Meta) (MetaResult, error) {
	m, err := m.check()
	if err != nil {
		return MetaResult{}, err
	}
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return MetaResult{}, err
	}
	if d.inPersonal(f.Path) {
		return d.personalMeta(f, m)
	}
	if m.Kind != "" {
		return MetaResult{}, errors.New("a team document's kind changes only by promotion")
	}
	if m.Name != nil {
		return MetaResult{}, errors.New("a published domain is never renamed; publish a new domain document instead")
	}
	r, err := d.release(f.Path, relOpts{mode: modeRelease, edit: func(doc *bp.Document) ([]string, error) { return m.apply(doc), nil }})
	if err != nil {
		return MetaResult{}, err
	}
	return MetaResult{Path: r.Path, Version: r.Version, Keys: r.keys}, nil
}

// Track gives a Personal note its kind and parent (*Track*, `kalka
// track`): intent only, written in place.
func (d *Node) Track(path, kind string, domain string, parents []string) (MetaResult, error) {
	if kind == "" {
		kind = bp.KindBlueprint
	}
	m := Meta{Kind: kind, Parents: parents, SetParent: len(parents) > 0}
	if domain != "" {
		m.Name = &domain
	}
	m, err := m.check()
	if err != nil {
		return MetaResult{}, err
	}
	if kind == bp.KindDomain && (m.Name == nil || *m.Name == "") {
		return MetaResult{}, errors.New("a domain draft needs its name")
	}
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return MetaResult{}, err
	}
	if !d.inPersonal(f.Path) {
		return MetaResult{}, fmt.Errorf("%s is not in Personal; a team document already has its kind", d.rel(f.Path))
	}
	return d.personalMeta(f, m)
}

func (d *Node) inPersonal(path string) bool {
	_, inTeam := d.teamDirAt(path)
	return !inTeam
}

// personalMeta writes a change of intent into a Personal document. Its
// identity keys are never written there (spec 14).
func (d *Node) personalMeta(f *store.File, m Meta) (MetaResult, error) {
	doc, err := bp.Parse(f.Raw)
	if err != nil {
		return MetaResult{}, err
	}
	keys := m.apply(doc)
	if len(keys) == 0 {
		return MetaResult{Path: f.Path, Keys: []string{}}, nil
	}
	if err := d.Store.Update(f, doc); err != nil {
		return MetaResult{}, err
	}
	return MetaResult{Path: f.Path, Keys: keys}, nil
}

// releasedOf is the released version the file's head names, read from
// its snapshot: what hand edits are compared with. ok is false when there
// is none here.
func (d *Node) releasedOf(path string, doc *bp.Document, ch merge.ReleaseChain) (*bp.Document, bool) {
	head, ok := ch.Head()
	if !ok || head.Release.Deleted {
		return nil, false
	}
	snap, err := d.Store.Snapshot(path, head.Release.Version)
	if err != nil || snap.PlanHash() != head.Release.Plan {
		return nil, false
	}
	return snap, true
}

// keyEdited is the refusal of a release over hand edits of kalka_ keys.
func keyEdited(keys []string) error {
	return &Error{Kind: KindKeyEdited, Msg: fmt.Sprintf("%s changed by hand; kalka sets these keys (`%s meta`). Undo the edit (`%s meta --undo`) and set them through kalka", strings.Join(keys, ", "), name.Binary, name.Binary)}
}

// UndoKeys restores the kalka_ keys of a team document edited by hand to
// their released values (*Undo*, `kalka meta --undo`).
func (d *Node) UndoKeys(path string) (MetaResult, error) {
	f, err := d.Store.Load(d.resolve(path))
	if err != nil {
		return MetaResult{}, err
	}
	h, err := d.heldAt(f.Path)
	if err != nil {
		return MetaResult{}, fmt.Errorf("%s is not a document of a team", d.rel(f.Path))
	}
	ch := merge.Releases(entriesOf(f.Doc), f.Doc.KalkaID(), h.team())
	rel, ok := d.releasedOf(f.Path, f.Doc, ch)
	if !ok {
		return MetaResult{}, errors.New("the released version is not kept here; nothing to restore from")
	}
	keys := bp.KeyEdits(f.Doc, rel)
	if len(keys) == 0 {
		return MetaResult{Path: f.Path, Keys: []string{}}, nil
	}
	doc, err := bp.Parse(f.Raw)
	if err != nil {
		return MetaResult{}, err
	}
	doc.RestoreKeys(rel, keys)
	if err := d.Store.Update(f, doc); err != nil {
		return MetaResult{}, err
	}
	return MetaResult{Path: f.Path, Keys: keys}, nil
}

// identityChange says why a received release may not replace the
// released plan held here (spec 6.20): it changes the kind, other than a
// seed's promotion, or renames a domain. kalka_id cannot change, since a
// document is asked for by it. A modified client cannot rewrite identity.
func identityChange(held, in *bp.Document) string {
	if a, b := held.Kind(), in.Kind(); a != b && !(a == bp.KindSeed && b == bp.KindBlueprint) {
		return fmt.Sprintf("the release changes the kind from %s to %s; only a seed becomes a blueprint", a, b)
	}
	if held.IsDomain() && held.DomainName() != in.DomainName() {
		return fmt.Sprintf("the release renames domain %s to %s; a domain is never renamed", held.DomainName(), in.DomainName())
	}
	return ""
}
