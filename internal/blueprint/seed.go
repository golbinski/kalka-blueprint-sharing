package blueprint

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/golbinski/kalka/internal/name"
)

// Frontmatter keys of the document graph (spec 6.18).
const (
	KeyParent  = name.Product + "_parent"
	KeyCreated = name.Product + "_created"
)

func (d *Document) get(key string) string {
	v, _ := d.fm.Get(key)
	return strings.TrimSpace(v)
}

// IsSeed reports `kalka_kind: seed`.
func (d *Document) IsSeed() bool { return d.get(KeyKind) == KindSeed }

var uuidRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ParentItems are the items kalka_parent names: one, or a list [a, b].
func (d *Document) ParentItems() []string { return DomainList(d.get(KeyParent)) }

// PlanParent is the kalka_id of the parent plan node a document that is
// not a domain document names with kalka_parent (spec 6.18): a story's
// epic, or "" for a top-level blueprint.
func (d *Document) PlanParent() string {
	if d.IsDomain() {
		return ""
	}
	for _, s := range d.ParentItems() {
		if v := strings.ToLower(s); uuidRe.MatchString(v) {
			return v
		}
	}
	return ""
}

// Created is the `kalka_created:` time; ok is false if absent or unreadable.
func (d *Document) Created() (time.Time, bool) {
	t, err := time.Parse(time.RFC3339, d.get(KeyCreated))
	return t, err == nil
}

// SeedSpec is what budding needs (spec 6.11).
type SeedSpec struct {
	KalkaID string // the seed's new kalka_id
	Owner   string // the budding user
	Title   string
	Problem string
	Why     string
	At      time.Time
	// From is the id of the parent entry the seed starts from, or "".
	From string
}

var budBodyRe = regexp.MustCompile(`^budded: ([0-9a-f-]{36})$`)

// Bud splits a seed off parent: it returns the seed document and the
// signed budded entry, already appended to parent. Parent's frontmatter
// and body are not touched. Parent must have a kalka_id.
func Bud(parent *Document, spec SeedSpec, sign Signer) (*Document, *Entry, error) {
	pid := parent.KalkaID()
	if pid == "" {
		return nil, nil, errors.New("the parent needs a kalka_id first")
	}
	title := strings.TrimSpace(strings.ReplaceAll(spec.Title, "\n", " "))
	if title == "" {
		return nil, nil, errors.New("a seed needs a title")
	}
	if !emailRe.MatchString(spec.Owner) {
		return nil, nil, fmt.Errorf("owner %q is not an email address", spec.Owner)
	}
	anchor, re := "", ""
	var origin *Entry
	if spec.From != "" {
		for _, it := range parent.Items() {
			if it.Entry.ID == spec.From {
				origin = it.Entry
			}
		}
		if origin == nil {
			return nil, nil, fmt.Errorf("no entry with id %q in the parent", spec.From)
		}
		re = origin.ID
		if origin.Anchor != "" && parent.HasAnchor(origin.Anchor) {
			anchor = origin.Anchor
		}
	}
	problem := strings.TrimSpace(spec.Problem)
	if problem == "" && origin != nil {
		problem = quote(displayText(origin)) + "\n\n— " + origin.Kind + " by " + origin.Author + " on " + origin.Timestamp
	}
	if problem == "" {
		return nil, nil, errors.New("describe the problem the seed is about")
	}
	why := strings.TrimSpace(spec.Why)
	if why == "" {
		why = "Split off from \"" + parent.Title() + "\" to keep its scope."
	}
	at := spec.At.UTC().Format(time.RFC3339)
	var b strings.Builder
	fmt.Fprintf(&b, "---\n%s: %s\n%s: %s\n%s: %s\n", name.FrontmatterID, spec.KalkaID, name.FrontmatterOwner, spec.Owner, KeyKind, KindSeed)
	fmt.Fprintf(&b, "%s: %s\n---\n\n# %s\n\n## Problem\n\n%s\n\n## Why it was split off\n\n%s\n", KeyCreated, at, title, problem, why)
	seed, err := Parse([]byte(b.String()))
	if err != nil {
		return nil, nil, err
	}
	if seed.HasErrors() {
		return nil, nil, fmt.Errorf("the seed would be malformed: %s", seed.Problems()[0].Message)
	}
	e, err := Append(parent, KindBudded, spec.Owner, spec.At, anchor, re, "", "budded: "+spec.KalkaID+"\n"+title, sign)
	if err != nil {
		return nil, nil, err
	}
	return seed, e, nil
}

// AddBacklink appends the budded entry for an existing seed to parent,
// unless parent already has one for it: the retry of Bud's second write.
// from is the parent entry the seed started from, or "". It returns nil,
// nil when the backlink is already there. The budded entry is a seed's
// only link to its parent (spec 6.11).
func AddBacklink(parent, seed *Document, from, author string, at time.Time, sign Signer) (*Entry, error) {
	if !seed.IsSeed() {
		return nil, errors.New("this document is not a seed")
	}
	for _, it := range parent.Items() {
		if id, _, ok := it.Entry.Budded(); ok && id == seed.KalkaID() {
			return nil, nil
		}
	}
	anchor, re := "", ""
	for _, it := range parent.Items() {
		if from != "" && it.Entry.ID == from {
			re = from
			if it.Entry.Anchor != "" && parent.HasAnchor(it.Entry.Anchor) {
				anchor = it.Entry.Anchor
			}
		}
	}
	return Append(parent, KindBudded, author, at, anchor, re, "", "budded: "+seed.KalkaID()+"\n"+seed.Title(), sign)
}

// SeedParent finds, among docs, the one whose budded entry names the seed
// seedID: a seed's only link to where it came from (spec 6.11). It returns
// the index into docs, or -1.
func SeedParent(seedID string, docs []*Document) int {
	for i, d := range docs {
		if d == nil {
			continue
		}
		for _, it := range d.Items() {
			if id, _, ok := it.Entry.Budded(); ok && id == seedID {
				return i
			}
		}
	}
	return -1
}

// Budded parses a budded entry: the seed's kalka_id and title.
func (e *Entry) Budded() (seedID, title string, ok bool) {
	if e.Kind != KindBudded {
		return "", "", false
	}
	lines := strings.Split(Normalize(e.Body), "\n")
	if len(lines) > 0 && e.ReplyTo() != "" {
		lines = lines[1:]
	}
	if len(lines) == 0 {
		return "", "", false
	}
	m := budBodyRe.FindStringSubmatch(strings.TrimSpace(lines[0]))
	if m == nil {
		return "", "", false
	}
	return m[1], strings.TrimSpace(strings.Join(lines[1:], " ")), true
}

func displayText(e *Entry) string {
	b := Normalize(e.Body)
	if e.ReplyTo() != "" {
		_, b, _ = strings.Cut(b, "\n")
	}
	return strings.TrimSpace(b)
}

func quote(s string) string {
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight("> "+l, " ")
	}
	return strings.Join(lines, "\n")
}

// Promote turns a seed into a blueprint (spec 6.11): kalka_kind changes
// from seed to blueprint, the only kind change there is. Only the owner
// may; the caller checks.
func Promote(d *Document) error {
	if !d.IsSeed() {
		return errors.New("this document is not a seed")
	}
	d.SetFrontmatter(KeyKind, KindBlueprint)
	return nil
}

// NewKalkaID returns a fresh UUID v4 (spec 6.2).
func NewKalkaID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// graphProblems checks the shape of kalka_parent in a document that is
// not a domain document (spec 6.2).
//
// One graph (spec 6.18): a top-level blueprint names one or more domain
// pins, its scope; a story names exactly one plan parent, its epic, and
// takes the epic's domains.
func (d *Document) graphProblems() []Problem {
	if d.IsDomain() {
		return nil
	}
	var out []Problem
	line := d.fm.KeyLine(KeyParent)
	var ids, pins int
	for _, s := range d.ParentItems() {
		switch _, pin := ParseDomainRef(s); {
		case uuidRe.MatchString(strings.ToLower(s)):
			ids++
		case pin:
			pins++
		case strings.Contains(s, "/"):
			// A pin that does not parse: R002 says how to write one.
		default:
			out = append(out, NewProblem("F014", line, fmt.Sprintf("kalka_parent names a parent plan node by its kalka_id, or domains as pins <team>/<domain>@v<N> (have %q); it is ignored", s)))
		}
	}
	switch {
	case ids > 1:
		out = append(out, NewProblem("P014", line, "kalka_parent names more than one plan node; the plan is a tree, so a story has one parent"))
	case ids == 1 && pins > 0:
		out = append(out, NewProblem("P013", line, "a story takes its epic's domains and names none of its own; name the domain in the epic's kalka_parent, or drop the pins here"))
	}
	if v := d.get(KeyDomain); v != "" {
		p := NewProblem("F017", d.fm.KeyLine(KeyDomain), "kalka_domain is a domain document's own name; a blueprint names the domains it rests on in kalka_parent, so it is ignored")
		if d.get(KeyParent) == "" {
			i := d.fm.find(KeyDomain)
			raw := strings.TrimRight(content(d.fm.Lines[i]), " \t")
			p.Fix = &Fix{Text: KeyParent + ": " + v, Line: i + 1, Column: 1, EndLine: i + 1, EndColumn: utf8.RuneCountInString(raw) + 1}
		}
		out = append(out, p)
	}
	return out
}

// ParentFix is a fix replacing the item old of kalka_parent with repl,
// or nil when the line does not hold it.
func (d *Document) ParentFix(old, repl string) *Fix {
	if d.fm == nil {
		return nil
	}
	i := d.fm.find(KeyParent)
	if i < 0 {
		return nil
	}
	line := content(d.fm.Lines[i])
	at := strings.Index(line, old)
	if at < 0 {
		return nil
	}
	col := utf8.RuneCountInString(line[:at]) + 1
	return &Fix{Text: repl, Line: i + 1, Column: col, EndLine: i + 1, EndColumn: col + utf8.RuneCountInString(old)}
}
