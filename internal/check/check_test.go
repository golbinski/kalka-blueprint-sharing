package check

import (
	"crypto/ed25519"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/store"
)

func domainFile(t *testing.T, path, team string, v int, text string) {
	t.Helper()
	fm := "---\nkalka_kind: domain\nkalka_domain: loans\n"
	if team != "" {
		fm += "kalka_team: " + team + "\n"
	}
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(fm+"kalka_version: "+string(rune('0'+v))+"\n---\n# Loans\n\n"+text+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// released writes doc to path with a release of version v added, signed
// by its owner, and keeps the plan as the team's snapshot of v.
func released(t *testing.T, teamDir, path string, doc *bp.Document, v int64) {
	t.Helper()
	seed := sha256.Sum256([]byte("ewa"))
	key := ed25519.NewKeyFromSeed(seed[:])
	sign := bp.Signer{Fn: func(m []byte) []byte { return ed25519.Sign(key, m) }}
	doc.SetFrontmatter(bp.KeyVersion, strconv.FormatInt(v, 10))
	r, err := bp.NewRelease(doc, "ewa@example.org", time.Date(2026, 11, 25, 9, int(v), 0, 0, time.UTC), v, false, nil, "", sign)
	if err != nil {
		t.Fatal(err)
	}
	if err := doc.AddEntry(r); err != nil {
		t.Fatal(err)
	}
	plan, err := store.PlanOnly(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := (store.Snapshots{Dir: store.SnapshotDir(teamDir), Zip: v%2 == 1}).Put(doc.KalkaID(), v, plan); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, doc.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A version is the team's snapshot of it, or the live document when it
// holds that release's plan; unreleased edits stand for no version, and a
// document naming no team serves any team (spec 6.19, 12.4, 18.2).
func TestFolderVersions(t *testing.T) {
	team := filepath.Join(t.TempDir(), "lending")
	path := filepath.Join(team, "loans", "lending-loans-domain.md")
	os.MkdirAll(filepath.Dir(path), 0o755)
	doc, err := bp.Parse([]byte("---\nkalka_kind: domain\nkalka_id: 6b1f0c2e-8a7d-4e3b-9f51-0d2c4a6e8b13\nkalka_team: lending\nkalka_owner: ewa@example.org\nkalka_domain: loans\n---\n# Loans\n\nkept one\n"))
	if err != nil {
		t.Fatal(err)
	}
	released(t, team, path, doc, 1)
	doc, _ = bp.Parse([]byte(strings.Replace(string(doc.Bytes()), "kept one", "kept two", 1)))
	released(t, team, path, doc, 2)
	// An edit not released yet.
	os.WriteFile(path, []byte(strings.Replace(string(doc.Bytes()), "kept two", "live draft", 1)), 0o644)

	f := NewFolder(filepath.Dir(team))
	if got := f.Latest("lending", "loans"); got != 2 {
		t.Fatalf("latest %d", got)
	}
	for v, want := range map[int64]string{1: "kept one", 2: "kept two"} {
		if d := f.Version("lending", "loans", v); d == nil || !strings.Contains(d.Body(), want) {
			t.Fatalf("v%d is not the snapshot", v)
		}
	}
	if f.Version("lending", "loans", 3) != nil || f.Version("desk", "loans", 1) != nil {
		t.Fatal("found what is not there")
	}
	// A snapshot whose plan is not the release's does not count.
	sn := store.Snapshots{Dir: store.SnapshotDir(team)}
	forged, _ := sn.Get("6b1f0c2e-8a7d-4e3b-9f51-0d2c4a6e8b13", 1)
	sn.Put("6b1f0c2e-8a7d-4e3b-9f51-0d2c4a6e8b13", 1, []byte(strings.Replace(string(forged), "kept one", "forged", 1)))
	if NewFolder(team).Version("lending", "loans", 1) != nil {
		t.Fatal("a forged snapshot counts")
	}

	repo := t.TempDir()
	domainFile(t, filepath.Join(repo, "docs", "loans.md"), "", 4, "repository copy")
	g := NewFolder(filepath.Join(repo, "docs", "loans.md"))
	if d := g.Version("anyone", "loans", 4); d == nil {
		t.Fatal("a document with no team does not serve")
	}
}

func TestDomainRules(t *testing.T) {
	dir := t.TempDir()
	domainFile(t, filepath.Join(dir, "lending-loans-domain.md"), "lending", 2, "two")
	f := NewFolder(dir)
	rules := func(fm string, ds Domains) string {
		d, err := bp.Parse([]byte("---\n" + fm + "\n---\n# Holds\n"))
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, p := range Document(d, Options{Domains: ds}).Problems {
			if p.Rule[0] == 'R' {
				ids = append(ids, p.Rule)
			}
		}
		return strings.Join(ids, " ")
	}
	for _, c := range []struct {
		fm   string
		ds   Domains
		want string
	}{
		{"kalka_parent: lending/loans@v2", f, ""},
		{"kalka_parent: lending/loans@v1", f, "R001 R003"},
		{"kalka_parent: lending/loans@v2", nil, "R001"},
		{"kalka_parent: lending/loans", f, "R002"},
		{"kalka_title: no domain", f, ""},
	} {
		if got := rules(c.fm, c.ds); got != c.want {
			t.Errorf("%s: %q, want %q", c.fm, got, c.want)
		}
	}
}

// writeDomain writes version v of lending/loans with a glossary and
// invariants, as the live file or as a snapshot.
func writeDomain(t *testing.T, dir string, v int, snapshot bool, glossary, invariants string) {
	t.Helper()
	name := "lending-loans-domain.md"
	if snapshot {
		name = "lending-loans-domain@v" + string(rune('0'+v)) + ".md"
	}
	domainFile(t, filepath.Join(dir, name), "lending", v, "```glossary v2\n"+glossary+"```\n\n## Rules\n\n```invariants v2\n"+invariants+"```")
}

const (
	glossV1 = "term loan: One item lent to one member\n  alias borrowing\nterm member: Someone with a card\n"
	glossV2 = glossV1 + "  alias patron\n"
	invV1   = "invariant I1: A loan is renewed at most twice\ninvariant I3: A member has at most ten loans\n"
	invV2   = "invariant I1: A loan is renewed at most twice\n"
)

func lendingFolder(t *testing.T) *Folder {
	dir := t.TempDir()
	writeDomain(t, dir, 1, true, glossV1, invV1)
	writeDomain(t, dir, 2, true, glossV2, invV2)
	writeDomain(t, dir, 2, false, glossV2, invV2)
	return NewFolder(dir)
}

func plan(t *testing.T, version, body string) *bp.Document {
	d, err := bp.Parse([]byte("---\nkalka_parent: lending/loans@" + version + "\n---\n# Renewals\n\n" + body))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func ruleList(ps []bp.Problem, prefixes string) string {
	var ids []string
	for _, p := range ps {
		if strings.ContainsRune(prefixes, rune(p.Rule[0])) {
			ids = append(ids, p.Rule)
		}
	}
	return strings.Join(ids, " ")
}

const guardsTrace = "```trace v2\nlane business\nstep B1: A borrowing is renewed\n  guards loans#I1\n  guards loans#I3\nlane code\n```\n"

func TestDomainInvariantsAndTerms(t *testing.T) {
	f := lendingFolder(t)
	body := "A member renews a Borrowing.\n\n" + guardsTrace
	r := Document(plan(t, "v1", body), Options{Domains: f})
	if got := ruleList(r.Problems, "GIR"); got != "R003 G020 G020 I040" {
		t.Errorf("v1: %q", got)
	}
	var fix *bp.Fix
	for _, p := range r.Problems {
		if p.Rule == "G020" && p.Fix != nil {
			fix = p.Fix
		}
	}
	if fix == nil || fix.Text != "Loan" || fix.Line != 6 || fix.Column != 19 || fix.EndColumn != 28 {
		t.Errorf("fix %+v", fix)
	}
	if r.Glossary.State != GlossaryHeld || r.Glossary.Ref != "lending/loans@v1" || len(r.Glossary.Terms) != 2 {
		t.Errorf("glossary %+v", r.Glossary)
	}

	// v2 has no I3: an error against v2 itself.
	r = Document(plan(t, "v2", body), Options{Domains: f})
	if got := ruleList(r.Problems, "GIR"); got != "G020 G020 I020" {
		t.Errorf("v2: %q", got)
	}
	// Not kept here: one R001, nothing else checked.
	r = Document(plan(t, "v7", body), Options{Domains: f})
	if got := ruleList(r.Problems, "GIR"); got != "R001" || r.Glossary.State != GlossaryNotKept {
		t.Errorf("v7: %q %s", got, r.Glossary.State)
	}
	// No domain reference at all: the guards cannot resolve.
	d, _ := bp.Parse([]byte("# Renewals\n\n" + guardsTrace))
	if got := ruleList(Document(d, Options{Domains: f}).Problems, "GIR"); got != "I020 I020" {
		t.Errorf("no reference: %q", got)
	}
}

// A blueprint is linked and checked against its own glossary, a leaf
// below its domain path when it names one (spec 6.16).
func TestOwnGlossary(t *testing.T) {
	src := "# Shelving\n\n```glossary v2\nterm returns cart: The trolley returned books wait on\n  alias trolley\n```\n\nEach book on the Trolley is labelled.\n"
	d, err := bp.Parse([]byte(src))
	if err != nil {
		t.Fatal(err)
	}
	r := Document(d, Options{})
	if r.Glossary.State != GlossaryHeld || !r.Glossary.Own || r.Glossary.Ref != "" || len(r.Glossary.Terms) != 1 {
		t.Fatalf("glossary %+v", r.Glossary)
	}
	var alias *bp.Problem
	for i, p := range r.Problems {
		if p.Rule == "G008" {
			t.Errorf("G008 in a blueprint with no domain: %s", p.Message)
		}
		if p.Rule == "G020" {
			alias = &r.Problems[i]
		}
	}
	if alias == nil || !strings.Contains(alias.Message, "this blueprint's glossary") || alias.Fix == nil || alias.Fix.Text != "Returns cart" {
		t.Errorf("alias %+v", alias)
	}
	// Naming a domain, its own words are linked below the domain's.
	d, _ = bp.Parse([]byte("---\nkalka_parent: lending/loans@v1\n---\n" + src))
	r = Document(d, Options{Domains: lendingFolder(t)})
	if len(r.Glossary.Terms) != 3 || r.Glossary.Terms[2].Term != "returns cart" || ruleList(r.Problems, "GD") != "G020" {
		t.Errorf("with a domain: %+v %q", r.Glossary, ruleList(r.Problems, "GD"))
	}
	// A word of the path redefined outside a for block is D010.
	d, _ = bp.Parse([]byte("---\nkalka_parent: lending/loans@v1\n---\n# Loans\n\n```glossary v2\nterm loan: A book out\n```\n"))
	if got := ruleList(Document(d, Options{Domains: lendingFolder(t)}).Problems, "D"); got != "D010" {
		t.Errorf("redefined: %q", got)
	}
}

func TestMatrixAndImpact(t *testing.T) {
	f := lendingFolder(t)
	p := plan(t, "v1", "## Plan\n\n```invariants v2\naffects loans#I3\ninvariant N1: A renewal is logged\n```\n\nThe member returns the borrowing.\n\n"+guardsTrace)
	r := Document(p, Options{Domains: f})
	rows := Matrix(p, r.Context, nil)
	_ = r
	var got []string
	for _, row := range rows {
		got = append(got, row.Ref+"/"+strings.Join(row.Gaps, ",")+"/"+itoa(len(row.GuardedBy))+"/"+row.Statement)
	}
	want := "N1/unguarded,unverified/0/A renewal is logged loans#I3//1/A member has at most ten loans loans#I1//1/A loan is renewed at most twice"
	if strings.Join(got, " ") != want {
		t.Errorf("matrix %v", got)
	}

	// The owner of loans, releasing v3 from a text without I1 and with
	// "returning" as a new alias of loan.
	dom := f.Version("lending", "loans", 2)
	next, _ := bp.Parse([]byte(strings.Replace(strings.Replace(string(dom.Bytes()), "  alias borrowing\n", "  alias borrowing\n  alias returns\n", 1), "invariant I1: A loan is renewed at most twice\n", "invariant I2: x\n", 1)))
	imp := Impact(next, map[string]*bp.Document{"renewals.md": p}, f)
	if len(imp) != 1 || ruleList(imp[0].Problems, "GI") != "I040 I040 G030" {
		t.Fatalf("impact %+v", imp)
	}
	rows = Matrix(dom, DomainContext{}, nil)
	ReferencedBy(rows, dom, map[string]*bp.Document{"renewals.md": p})
	if len(rows) != 1 || len(rows[0].ReferencedBy) != 1 {
		t.Errorf("referenced by %+v", rows)
	}
}

func itoa(n int) string { return string(rune(0x30 + n)) }

// A domain that moved away keeps resolving at its kept versions from its
// tombstone; pins to it, a blueprint's and a subdomain's, are R004 with
// the new pin as the fix (spec 20.7).
func TestMovedDomain(t *testing.T) {
	root := t.TempDir()
	team := filepath.Join(root, "lending")
	path := filepath.Join(team, "lending-loans-domain.md")
	os.MkdirAll(team, 0o755)
	id := "6b1f0c2e-8a7d-4e3b-9f51-0d2c4a6e8b13"
	doc, _ := bp.Parse([]byte("---\nkalka_kind: domain\nkalka_id: " + id + "\nkalka_team: lending\nkalka_owner: ewa@example.org\nkalka_domain: loans\n---\n# Loans\n\n```glossary v2\nterm loan: One copy lent\n```\n"))
	released(t, team, path, doc, 1)
	doc.SetFrontmatter(bp.KeyMovedTo, "platform/9c1d2e3f-0a4b-4c5d-8e6f-7a8b9c0d1e2f")
	os.MkdirAll(filepath.Join(team, ".kalka", "tombstones"), 0o755)
	os.WriteFile(filepath.Join(team, ".kalka", "tombstones", id+".md"), doc.Bytes(), 0o644)
	os.Remove(path)
	os.WriteFile(filepath.Join(team, "sub.md"), []byte("---\nkalka_kind: domain\nkalka_domain: loans.desk\nkalka_team: lending\nkalka_parent: lending/loans@v1\nkalka_version: 1\n---\n# Desk\n"), 0o644)

	f := NewFolder(root)
	if f.Version("lending", "loans", 1) == nil {
		t.Fatal("the moved domain's v1 does not resolve")
	}
	bpDoc, _ := bp.Parse([]byte("---\nkalka_parent: lending/loans@v1\n---\n# Renewals\n\nA loan.\n"))
	for name, d := range map[string]*bp.Document{"blueprint": bpDoc, "subdomain": f.Version("lending", "loans.desk", 1)} {
		var r004 *bp.Problem
		ps := Document(d, Options{Domains: f.Tree(), Docs: f}).Problems
		for i, p := range ps {
			if p.Rule == "R001" || p.Rule == "D002" {
				t.Errorf("%s: %s %s", name, p.Rule, p.Message)
			}
			if p.Rule == "R004" {
				r004 = &ps[i]
			}
		}
		if r004 == nil || r004.Fix == nil || r004.Fix.Text != "platform/loans@v2" {
			t.Errorf("%s: R004 %+v", name, r004)
		}
	}
}
