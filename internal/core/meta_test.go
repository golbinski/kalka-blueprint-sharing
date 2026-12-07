package core

import (
	"errors"
	"os"
	"strings"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

// The kalka_ keys are kalka's (spec 6.20): `meta` releases a team
// document's change at once; a hand edit is flagged and refused, and
// Undo restores it.
func TestMetaAndHandEdits(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example", "courier@parcels.example")
	depot, courier := ns[0], ns[1]
	path := depot.writeDomain("parcels-lockers-domain.md")
	depot.release(path, "")

	issue := "jira:PAR-7"
	r, err := depot.d.SetMeta(path, Meta{Issue: &issue})
	if err != nil || r.Version != 2 || strings.Join(r.Keys, ",") != bp.KeyIssue {
		t.Fatalf("meta: %+v %v", r, err)
	}
	if _, err := depot.d.SetMeta(path, Meta{Issue: &issue}); err == nil {
		t.Fatal("a change to the same value released")
	}
	if _, err := depot.d.SetMeta(path, Meta{Kind: bp.KindBlueprint}); err == nil {
		t.Fatal("a team document's kind changed")
	}
	f, _ := depot.d.Store.Load(path)
	id := f.Doc.KalkaID()
	depot.replicate(courier)
	cpath, _ := courier.teamFile(id)
	if _, err := courier.d.SetMeta(cpath, Meta{Issue: &issue}); err == nil {
		t.Fatal("a non-owner changed the properties")
	}

	// A hand edit of a kalka_ key: flagged, refused, undone.
	editFile(t, depot, path, "kalka_issue: jira:PAR-7", "kalka_issue: jira:PAR-8")
	waitStored(t, depot, path, "PAR-8")
	v, err := depot.d.Document(t.Context(), depot.d.rel(path))
	if err != nil || strings.Join(v.KeyEdits, ",") != bp.KeyIssue {
		t.Fatalf("flagged: %v %v", v.KeyEdits, err)
	}
	editFile(t, depot, path, "the lockers at one depot.", "the lockers at one depot, numbered.")
	_, err = depot.d.Release(path, "", nil)
	var ke *Error
	if !errors.As(err, &ke) || ke.Kind != KindKeyEdited || !strings.Contains(ke.Msg, bp.KeyIssue) {
		t.Fatalf("release over a hand edit: %v", err)
	}
	if u, err := depot.d.UndoKeys(path); err != nil || strings.Join(u.Keys, ",") != bp.KeyIssue {
		t.Fatalf("undo: %+v %v", u, err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "kalka_issue: jira:PAR-7") || !strings.Contains(string(raw), "numbered") {
		t.Fatalf("undo restored the wrong thing:\n%s", raw)
	}
	if r := depot.release(path, "numbering"); r.Version != 3 {
		t.Fatalf("release after undo: v%d", r.Version)
	}
}

// Personal holds intent: Track gives a note its kind and parent, written
// in place; Publish asks the kind and writes the identity.
func TestTrackAndPublishAs(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example")
	depot := ns[0]
	depot.write("personal/notes.md", "# Lockers\n\nWhat a locker bank is.\n")
	path := depot.path("personal/notes.md")
	waitStored(t, depot, path, "Lockers")
	if _, err := depot.d.Track(path, bp.KindDomain, "", nil); err == nil {
		t.Fatal("a domain draft tracked without its name")
	}
	if _, err := depot.d.Track(path, bp.KindBlueprint, "", []string{"parcels/lockers@v1"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if !strings.Contains(string(raw), "kalka_kind: blueprint") || !strings.Contains(string(raw), "kalka_parent: parcels/lockers@v1") || strings.Contains(string(raw), "kalka_id") {
		t.Fatalf("tracked:\n%s", raw)
	}

	depot.write("personal/lockers.md", "# Lockers\n\nWhat a locker bank is.\n")
	lpath := depot.path("personal/lockers.md")
	waitStored(t, depot, lpath, "Lockers")
	if _, err := depot.d.PublishAs(lpath, "", "", PublishAs{Kind: bp.KindDomain}); err == nil {
		t.Fatal("a domain published without its name")
	}
	r, err := depot.d.PublishAs(lpath, "", "", PublishAs{Kind: bp.KindDomain, Name: "lockers"})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := depot.d.Store.Load(r.Path)
	if !f.Doc.IsDomain() || f.Doc.DomainName() != "lockers" || f.Doc.KalkaID() == "" || r.Version != 1 {
		t.Fatalf("published as %q %q v%d", f.Doc.Kind(), f.Doc.DomainName(), r.Version)
	}
}

// A receiver refuses a release that renames a domain or changes the kind
// (spec 6.20): a modified client cannot rewrite identity.
func TestReceiverRefusesIdentityChange(t *testing.T) {
	_, ns := teamOfN(t, "depot@parcels.example", "courier@parcels.example")
	depot, courier := ns[0], ns[1]
	path := depot.writeDomain("parcels-lockers-domain.md")
	depot.release(path, "")
	f, _ := depot.d.Store.Load(path)
	id := f.Doc.KalkaID()
	depot.replicate(courier)

	for _, c := range []struct {
		key, value, want string
	}{
		{bp.KeyDomain, "bins", "renames domain lockers to bins"},
		{bp.KeyKind, bp.KindBlueprint, "changes the kind from domain to blueprint"},
	} {
		forged, _ := bp.Parse(f.Doc.Bytes())
		forged.SetFrontmatter(c.key, c.value)
		forged.SetFrontmatter(bp.KeyVersion, "2")
		e, err := bp.NewRelease(forged, depot.email, depot.w.now(), 2, false, nil, "", depot.d.signerAt(f.Path))
		if err != nil {
			t.Fatal(err)
		}
		forged.AddEntry(e)
		os.WriteFile(path, forged.Bytes(), 0o644)
		waitStored(t, depot, path, c.key+": "+c.value)
		res := courier.replicate(depot)
		if !refusedWith(res, c.want) {
			t.Fatalf("%s: refusals %+v", c.key, res.Refused)
		}
		if _, doc := courier.teamFile(id); doc.DomainName() != "lockers" || !doc.IsDomain() {
			t.Fatalf("%s: the courier took it", c.key)
		}
	}
}
