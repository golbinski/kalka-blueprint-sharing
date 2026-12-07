package store

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	bp "github.com/golbinski/kalka/internal/blueprint"
)

const snapDoc = "---\r\nkalka_id: 0d4e2f6a-1b3c-4d5e-8f70-a1b2c3d4e5f6\r\nkalka_team: lending\r\n---\r\n# Loans\r\n\r\nThe words of the desk.\r\n"

// A snapshot is the plan alone, and parses back to the same plan hash.
func TestPlanOnly(t *testing.T) {
	d, err := bp.Parse([]byte(snapDoc + "\r\n## Review log\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := PlanOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	if PlanHashOf(raw) != d.PlanHash() {
		t.Fatal("plan hash changed")
	}
	again, _ := bp.Parse(raw)
	if raw2, _ := PlanOnly(again); string(raw2) != string(raw) {
		t.Fatal("not idempotent")
	}
}

// Versions are written zipped or plain, read in both, even mixed; a
// version written in the other format replaces the first; Drop removes all.
func TestSnapshotStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "lending", ".kalka", "snapshots")
	const id = "0d4e2f6a-1b3c-4d5e-8f70-a1b2c3d4e5f6"
	zipped, plain := Snapshots{Dir: dir, Zip: true}, Snapshots{Dir: dir}
	if err := zipped.Put(id, 1, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := plain.Put(id, 2, []byte("two")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, id+".zip")); err != nil {
		t.Fatal("no zip")
	}
	if _, err := os.Stat(filepath.Join(dir, id, "v2.md")); err != nil {
		t.Fatal("no plain file")
	}
	if got := zipped.Versions(id); !slices.Equal(got, []int64{1, 2}) {
		t.Fatalf("versions %v", got)
	}
	if raw, ok := plain.Get(id, 1); !ok || string(raw) != "one" {
		t.Fatal("v1 not read from the zip")
	}
	// Re-issued as a plain file: the zip loses it (and goes, being empty).
	plain.Put(id, 1, []byte("one again"))
	if raw, _ := zipped.Get(id, 1); string(raw) != "one again" {
		t.Fatalf("v1 %q", raw)
	}
	if _, err := os.Stat(filepath.Join(dir, id+".zip")); !os.IsNotExist(err) {
		t.Fatal("empty zip kept")
	}
	if got := zipped.IDs(); !slices.Equal(got, []string{id}) {
		t.Fatalf("ids %v", got)
	}
	zipped.Remove(id, 2)
	if got := zipped.Versions(id); !slices.Equal(got, []int64{1}) {
		t.Fatalf("after remove %v", got)
	}
	if err := zipped.Drop(id); err != nil {
		t.Fatal(err)
	}
	if len(zipped.Versions(id)) != 0 || len(zipped.IDs()) != 0 {
		t.Fatal("not dropped")
	}
	if zipped.Put("../x", 1, []byte("x")) == nil {
		t.Fatal("bad id taken")
	}
}
