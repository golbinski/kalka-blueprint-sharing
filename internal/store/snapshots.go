package store

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/fsutil"
)

// Snapshots are the released versions of a team's documents (spec 6.19),
// kept under <team>/.kalka/snapshots/ by kalka_id: one zip per document,
// <id>.zip with an entry v<N>.md per version, or plain files <id>/v<N>.md.
// Readers accept both, even mixed; Zip decides how new versions are
// written. A snapshot holds the plan only (frontmatter and body, no review
// log). Whether a version counts is the caller's business: Put keeps what
// it is given, replacing a version whose plan differs.
type Snapshots struct {
	Dir string
	Zip bool
}

// SnapshotDir is a team folder's snapshot folder.
func SnapshotDir(teamDir string) string { return filepath.Join(teamDir, ".kalka", "snapshots") }

var snapEntryRe = regexp.MustCompile(`^v([1-9][0-9]{0,17})\.md$`)

// MaxSnapshot bounds one version's size, as for a live file.
const MaxSnapshot = bp.MaxFile

// PlanOnly is a document's plan as a snapshot keeps it: the frontmatter
// and the body, with no review entries. It parses back to the same plan
// hash.
func PlanOnly(doc *bp.Document) ([]byte, error) {
	p, err := bp.Compose(doc, doc.EOL(), nil, nil)
	if err != nil {
		return nil, err
	}
	if p.PlanHash() != doc.PlanHash() {
		return nil, errors.New("the plan does not survive without its entries")
	}
	return p.Bytes(), nil
}

// PlanHashOf is the plan hash of a snapshot's bytes, or "" when they do
// not parse.
func PlanHashOf(raw []byte) string {
	d, err := bp.Parse(raw)
	if err != nil {
		return ""
	}
	return d.PlanHash()
}

func (s Snapshots) zipPath(id string) string { return filepath.Join(s.Dir, id+".zip") }
func (s Snapshots) plainPath(id string, v int64) string {
	return filepath.Join(s.Dir, id, fmt.Sprintf("v%d.md", v))
}

func validID(id string) bool {
	return id != "" && !strings.ContainsAny(id, `/\.:`) && len(id) <= 64
}

// readZip reads every version in id's zip.
func (s Snapshots) readZip(id string) map[int64][]byte {
	out := map[int64][]byte{}
	r, err := zip.OpenReader(s.zipPath(id))
	if err != nil {
		return out
	}
	defer r.Close()
	for _, f := range r.File {
		m := snapEntryRe.FindStringSubmatch(f.Name)
		if m == nil || f.UncompressedSize64 > MaxSnapshot {
			continue
		}
		v, _ := strconv.ParseInt(m[1], 10, 64)
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(io.LimitReader(rc, MaxSnapshot+1))
		rc.Close()
		if err == nil && len(raw) <= MaxSnapshot {
			out[v] = raw
		}
	}
	return out
}

// plainVersions lists the plain files of id.
func (s Snapshots) plainVersions(id string) []int64 {
	ents, err := os.ReadDir(filepath.Join(s.Dir, id))
	if err != nil {
		return nil
	}
	var out []int64
	for _, e := range ents {
		if m := snapEntryRe.FindStringSubmatch(e.Name()); m != nil && !e.IsDir() {
			v, _ := strconv.ParseInt(m[1], 10, 64)
			out = append(out, v)
		}
	}
	return out
}

// Get reads version v of id: the plain file first, then the zip.
func (s Snapshots) Get(id string, v int64) ([]byte, bool) {
	if !validID(id) || v < 1 {
		return nil, false
	}
	if raw, err := os.ReadFile(s.plainPath(id, v)); err == nil && len(raw) <= MaxSnapshot {
		return raw, true
	}
	raw, ok := s.readZip(id)[v]
	return raw, ok
}

// Versions lists the versions kept of id, ascending.
func (s Snapshots) Versions(id string) []int64 {
	if !validID(id) {
		return nil
	}
	seen := map[int64]bool{}
	for v := range s.readZip(id) {
		seen[v] = true
	}
	for _, v := range s.plainVersions(id) {
		seen[v] = true
	}
	out := make([]int64, 0, len(seen))
	for v := range seen {
		out = append(out, v)
	}
	slices.Sort(out)
	return out
}

// Plans maps each kept version of id to its plan hash.
func (s Snapshots) Plans(id string) map[int64]string {
	out := map[int64]string{}
	for _, v := range s.Versions(id) {
		if raw, ok := s.Get(id, v); ok {
			if h := PlanHashOf(raw); h != "" {
				out[v] = h
			}
		}
	}
	return out
}

// IDs lists the documents with kept versions.
func (s Snapshots) IDs() []string {
	ents, err := os.ReadDir(s.Dir)
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	for _, e := range ents {
		id := strings.TrimSuffix(e.Name(), ".zip")
		if (e.IsDir() || id != e.Name()) && validID(id) {
			seen[id] = true
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

// Put keeps version v of id. A version already kept with the same bytes is
// left alone; one with other bytes is replaced (a version re-issued after
// a reassignment, spec 20.4).
func (s Snapshots) Put(id string, v int64, raw []byte) error {
	if !validID(id) || v < 1 {
		return fmt.Errorf("snapshot %q v%d: bad name", id, v)
	}
	if len(raw) > MaxSnapshot {
		return fmt.Errorf("snapshot %s v%d is too large", id, v)
	}
	if old, ok := s.Get(id, v); ok && bytes.Equal(old, raw) {
		return nil
	}
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	_ = fsutil.Hide(filepath.Dir(s.Dir))
	if s.Zip {
		vs := s.readZip(id)
		vs[v] = raw
		if err := s.writeZip(id, vs); err != nil {
			return err
		}
		return s.removePlain(id, v)
	}
	p := s.plainPath(id, v)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	if err := fsutil.WriteAtomic(p, raw, nil); err != nil {
		return err
	}
	return s.removeFromZip(id, v)
}

// Remove drops version v of id, in both formats.
func (s Snapshots) Remove(id string, v int64) error {
	if !validID(id) {
		return nil
	}
	if err := s.removePlain(id, v); err != nil {
		return err
	}
	return s.removeFromZip(id, v)
}

// Drop removes every version of id (a deletion for the team, spec 20.6).
func (s Snapshots) Drop(id string) error {
	if !validID(id) {
		return nil
	}
	if err := os.Remove(s.zipPath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.RemoveAll(filepath.Join(s.Dir, id))
}

func (s Snapshots) removePlain(id string, v int64) error {
	err := os.Remove(s.plainPath(id, v))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	_ = os.Remove(filepath.Join(s.Dir, id)) // only when empty
	return nil
}

func (s Snapshots) removeFromZip(id string, v int64) error {
	vs := s.readZip(id)
	if _, ok := vs[v]; !ok {
		return nil
	}
	delete(vs, v)
	if len(vs) == 0 {
		return os.Remove(s.zipPath(id))
	}
	return s.writeZip(id, vs)
}

// writeZip writes id's zip anew, through a temp file and rename, so a
// failed write leaves the old one.
func (s Snapshots) writeZip(id string, vs map[int64][]byte) error {
	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	keys := make([]int64, 0, len(vs))
	for v := range vs {
		keys = append(keys, v)
	}
	slices.Sort(keys)
	for _, v := range keys {
		f, err := w.Create(fmt.Sprintf("v%d.md", v))
		if err != nil {
			return err
		}
		if _, err := f.Write(vs[v]); err != nil {
			return err
		}
	}
	if err := w.Close(); err != nil {
		return err
	}
	return fsutil.WriteAtomic(s.zipPath(id), buf.Bytes(), nil)
}
