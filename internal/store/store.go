// Package store is the blueprint folder (spec 14): an index by path and
// kalka_id, a recursive watcher, atomic writes that check the file did not
// change underneath, conflict copies and safe names for new files.
package store

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"

	"github.com/fsnotify/fsnotify"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/fsutil"
)

// Debounce is how long the watcher waits for a file to settle.
const Debounce = 300 * time.Millisecond

// PersonalDir is the folder of Personal documents (spec 14). Files
// directly in the folder count as Personal too.
const PersonalDir = "personal"

// ScopeOf is the scope a path relative to the folder lies in (spec 14):
// the top-level folder holding it, or "" for Personal (the folder itself,
// personal/, and so on). Whether a top-level folder is a team's is for the
// caller, which knows the team logs; the store uses scopes to count
// duplicates and to look documents up.
func ScopeOf(rel string) string {
	rel = filepath.ToSlash(rel)
	top, _, nested := strings.Cut(rel, "/")
	if !nested || strings.EqualFold(top, PersonalDir) {
		return ""
	}
	return top
}

// ErrDuplicate means two files carry the same kalka_id (spec 14).
type ErrDuplicate struct {
	KalkaID string
	Paths   []string
}

func (e *ErrDuplicate) Error() string {
	return fmt.Sprintf("two files have kalka_id %s (%s): syncing it is refused until one is removed", e.KalkaID, strings.Join(e.Paths, ", "))
}

// File is a blueprint as read from disk for one operation.
type File struct {
	Path string
	Raw  []byte
	Doc  *bp.Document
}

// Info describes an indexed file.
type Info struct {
	Path       string `json:"path"`
	Rel        string `json:"rel"`
	KalkaID    string `json:"kalka_id,omitempty"`
	Title      string `json:"title,omitempty"`
	Owner      string `json:"owner,omitempty"`
	Rev        string `json:"rev,omitempty"`
	Entries    int    `json:"entries"`
	Errors     int    `json:"errors"`
	ParseError string `json:"parse_error,omitempty"`
	// Duplicate: another file in the same scope has this kalka_id.
	Duplicate bool      `json:"duplicate,omitempty"`
	Modified  time.Time `json:"modified"`
	// Scope is the top-level folder the file lies in, "" for Personal
	// (ScopeOf).
	Scope string `json:"scope,omitempty"`
	// Team, and for a domain document (spec 6.12) its domain and version.
	Team          string `json:"team,omitempty"`
	Domain        string `json:"domain,omitempty"`
	DomainVersion int64  `json:"domain_version,omitempty"`
	// Seed: kalka_kind is seed (spec 6.11); the page lists it under Seeds.
	Seed bool `json:"seed,omitempty"`
	// Parent is the kalka_id of the parent plan node (kalka_parent).
	Parent string `json:"parent,omitempty"`
	// Budded are the kalka_ids of the seeds split off this document, from
	// its budded entries: a seed's only link to its parent (spec 6.11).
	Budded []string `json:"-"`
	// Traces is the number of trace blocks, valid or not (spec 6.10).
	Traces int `json:"traces,omitempty"`
	// Issue is a valid kalka_issue (spec 6.2), as written; what the
	// tracker says about it is fetched by the reader (10.5).
	Issue string `json:"issue,omitempty"`
	// Archived: a valid kalka_archived; lists hide it by default.
	Archived bool `json:"archived,omitempty"`
	// New is how many comments and deviations by others the user has not
	// seen (filled in by core for the lists).
	New int `json:"new,omitempty"`
	// Activity is the newest entry's time, or the file's when it has none.
	Activity time.Time `json:"activity,omitzero"`
	// Version is the team's released version of a published blueprint,
	// and Unreleased tells that this copy's plan differs from it. Both
	// are filled by the node, not by the index.
	Version    int64 `json:"version,omitempty"`
	Unreleased bool  `json:"unreleased,omitempty"`
	// Approval is the approval state of a team document (spec 6.18), in
	// words for the lists: draft, approved, changed; ApprovedVersion the
	// version approved. Filled by the node.
	Approval        string `json:"approval,omitempty"`
	ApprovedVersion int64  `json:"approved_version,omitempty"`
	// Notes are the file's entries in short, for what is new since the
	// user last looked (core's read marks).
	Notes []Note `json:"-"`
	hash  [32]byte
}

// Note is one entry of a file, in short.
type Note struct {
	ID, Author, Kind string
	At               time.Time
}

// Event reports a change in the folder.
type Event struct {
	Path    string `json:"path"`
	Removed bool   `json:"removed,omitempty"`
	// External is false for changes caused by kalka's own writes.
	External bool `json:"external"`
}

// Store is one blueprint folder.
type Store struct {
	dir string
	// snapZip: new snapshot versions are written to one zip per document
	// (the default), else as plain files (spec 6.19).
	snapZip atomic.Bool

	mu    sync.Mutex
	index map[string]*Info    // by absolute path
	own   map[string][32]byte // content kalka wrote last, by path
	locks map[string]chan struct{}
	subs  map[chan Event]struct{}
}

// Open indexes dir, which must exist.
func Open(dir string) (*Store, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", abs)
	}
	s := &Store{dir: abs, index: map[string]*Info{}, own: map[string][32]byte{}, locks: map[string]chan struct{}{}, subs: map[chan Event]struct{}{}}
	s.snapZip.Store(true)
	s.scan(abs, nil)
	return s, nil
}

// Dir is the folder's absolute path.
func (s *Store) Dir() string { return s.dir }

// ignored reports whether a file or folder name is outside kalka's view.
func ignored(name string, isDir bool) bool {
	if strings.HasPrefix(name, ".") {
		return true
	}
	if isDir {
		return false
	}
	return !strings.EqualFold(filepath.Ext(name), ".md")
}

// dirsUnder lists root and the folders below it that are not ignored.
func dirsUnder(root string) []string {
	var out []string
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() {
			return nil
		}
		if p != root && ignored(d.Name(), true) {
			return filepath.SkipDir
		}
		out = append(out, p)
		return nil
	})
	return out
}

// scan indexes every blueprint under root; dirs, if not nil, collects the
// folders seen so the watcher can add them. changed, if not nil, is told
// of every file whose index entry changed.
func (s *Store) scan(root string, dirs *[]string, changed ...func(p string, external bool)) {
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if p != root && ignored(d.Name(), d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			if dirs != nil {
				*dirs = append(*dirs, p)
			}
			return nil
		}
		if c, ext := s.refresh(p); c {
			for _, f := range changed {
				f(p, ext)
			}
		}
		return nil
	})
}

// refresh re-reads one path into the index and reports whether it changed
// and whether the change came from outside kalka.
func (s *Store) refresh(p string) (changed, external bool) {
	raw, err := os.ReadFile(p)
	s.mu.Lock()
	defer s.mu.Unlock()
	old := s.index[p]
	if err != nil {
		if old == nil {
			return false, false
		}
		delete(s.index, p)
		return true, true
	}
	h := sha256.Sum256(raw)
	own, wasOwn := s.own[p]
	if wasOwn && own == h {
		delete(s.own, p)
	}
	if old != nil && old.hash == h {
		return false, false
	}
	info := &Info{Path: p, hash: h}
	info.Rel, _ = filepath.Rel(s.dir, p)
	info.Rel = filepath.ToSlash(info.Rel) // the page's and the API's form, on every system
	info.Scope = ScopeOf(info.Rel)
	if st, err := os.Stat(p); err == nil {
		info.Modified = st.ModTime().UTC()
	}
	if d, err := bp.Parse(raw); err != nil {
		info.ParseError = err.Error()
	} else {
		info.KalkaID, info.Title, info.Owner, info.Rev = d.KalkaID(), d.Title(), d.Owner(), d.Rev()
		info.Team, info.Domain, info.DomainVersion = d.Team(), d.DomainName(), d.DomainVersion()
		info.Seed, info.Traces = d.IsSeed(), len(d.Traces())
		info.Parent = d.PlanParent()
		if r, ok := d.Issue(); ok {
			info.Issue = r.String()
		}
		_, info.Archived = d.Archived()
		for _, it := range d.Items() {
			if e := it.Entry; e != nil {
				info.Entries++
				at, _ := time.Parse(bp.TimeLayout, e.Timestamp)
				info.Notes = append(info.Notes, Note{ID: e.ID, Author: e.Author, Kind: e.Kind, At: at})
				if id, _, ok := e.Budded(); ok {
					info.Budded = append(info.Budded, id)
				}
				if at.After(info.Activity) {
					info.Activity = at
				}
			}
		}
		for _, pr := range d.Problems() {
			if pr.Blocks {
				info.Errors++
			}
		}
	}
	if info.Activity.IsZero() {
		info.Activity = info.Modified
	}
	external = !(wasOwn && own == h)
	s.index[p] = info
	return true, external
}

// Info returns the index entry for an absolute path.
func (s *Store) Info(path string) (Info, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	i, ok := s.index[path]
	if !ok {
		return Info{}, false
	}
	return *i, true
}

// List returns the indexed files sorted by relative path, with duplicates
// within a scope flagged.
func (s *Store) List() []Info {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := map[[2]string]int{}
	for _, i := range s.index {
		if i.KalkaID != "" {
			count[[2]string{i.Scope, i.KalkaID}]++
		}
	}
	out := make([]Info, 0, len(s.index))
	for _, i := range s.index {
		c := *i
		c.Duplicate = c.KalkaID != "" && count[[2]string{c.Scope, c.KalkaID}] > 1
		out = append(out, c)
	}
	slices.SortFunc(out, func(a, b Info) int { return strings.Compare(a.Rel, b.Rel) })
	return out
}

// Contains resolves path and reports whether it lies inside the folder.
func (s *Store) Contains(path string) (string, bool) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", false
	}
	if real, err := filepath.EvalSymlinks(filepath.Dir(abs)); err == nil {
		abs = filepath.Join(real, filepath.Base(abs))
	}
	rel, err := filepath.Rel(s.dir, abs)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return abs, false
	}
	return abs, true
}

// Load reads a file inside the folder.
func (s *Store) Load(path string) (*File, error) {
	abs, ok := s.Contains(path)
	if !ok {
		return nil, fmt.Errorf("%s is not inside the blueprint folder %s", path, s.dir)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, err
	}
	d, err := bp.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", abs, err)
	}
	s.refresh(abs)
	return &File{Path: abs, Raw: raw, Doc: d}, nil
}

// Find returns the file with kalkaID anywhere in the folder, or nil if
// there is none. Two files with the same id give *ErrDuplicate.
func (s *Store) Find(kalkaID string) (*File, error) {
	return s.find(kalkaID, "")
}

// FindIn is Find within dir, such as a team's folder: documents are found
// by kalka_id within their scope (spec 14).
func (s *Store) FindIn(dir, kalkaID string) (*File, error) {
	return s.find(kalkaID, dir)
}

// SeedParent is the document whose budded entry names the seed seedID
// (spec 6.11), or nil. Of several, the first by path.
func (s *Store) SeedParent(seedID string) *File {
	seedID = strings.ToLower(seedID)
	s.mu.Lock()
	var paths []string
	for p, i := range s.index {
		if slices.Contains(i.Budded, seedID) {
			paths = append(paths, p)
		}
	}
	s.mu.Unlock()
	slices.Sort(paths)
	for _, p := range paths {
		if f, err := s.Load(p); err == nil {
			return f
		}
	}
	return nil
}

func (s *Store) find(kalkaID, dir string) (*File, error) {
	kalkaID = strings.ToLower(kalkaID)
	paths := s.pathsFor(kalkaID, dir)
	if len(paths) == 0 {
		// The watcher may lag behind: rescan before deciding it is new.
		s.scan(s.dir, nil)
		paths = s.pathsFor(kalkaID, dir)
	}
	var found []*File
	for _, p := range paths {
		f, err := s.Load(p)
		if err != nil {
			continue
		}
		if f.Doc.KalkaID() == kalkaID {
			found = append(found, f)
		}
	}
	switch len(found) {
	case 0:
		return nil, nil
	case 1:
		return found[0], nil
	}
	dup := &ErrDuplicate{KalkaID: kalkaID}
	for _, f := range found {
		dup.Paths = append(dup.Paths, f.Path)
	}
	return nil, dup
}

func (s *Store) pathsFor(id, dir string) []string {
	prefix := filepath.Clean(dir) + string(filepath.Separator)
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []string
	for p, i := range s.index {
		if i.KalkaID == id && (dir == "" || strings.HasPrefix(p, prefix)) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return out
}

// write stores data at path and records it as kalka's own write.
func (s *Store) write(path string, data, expect []byte) error {
	s.mu.Lock()
	s.own[path] = sha256.Sum256(data)
	s.mu.Unlock()
	if err := fsutil.WriteAtomic(path, data, expect); err != nil {
		s.mu.Lock()
		delete(s.own, path)
		s.mu.Unlock()
		return err
	}
	if changed, _ := s.refresh(path); changed {
		s.publish(Event{Path: path})
	}
	return nil
}

// Update replaces f's file with doc if the file still holds f.Raw;
// otherwise it returns fsutil.ErrChanged and the caller merges again.
func (s *Store) Update(f *File, doc *bp.Document) error {
	return s.write(f.Path, doc.Bytes(), f.Raw)
}

// Create writes a new blueprint under a sanitized version of the sender's
// suggested name, adding a numeric suffix if the name is taken.
func (s *Store) Create(doc *bp.Document, suggested string) (string, error) {
	return s.CreateIn(s.dir, doc, suggested)
}

// CreateIn is Create in a directory inside the folder, such as the
// directory of a seed's parent.
func (s *Store) CreateIn(dir string, doc *bp.Document, suggested string) (string, error) {
	if _, ok := s.Contains(dir); !ok && filepath.Clean(dir) != filepath.Clean(s.dir) {
		return "", fmt.Errorf("%s is outside the folder", dir)
	}
	base := SafeName(suggested)
	s.mu.Lock()
	var path string
	for i := 0; ; i++ {
		name := base + ".md"
		if i > 0 {
			name = fmt.Sprintf("%s-%d.md", base, i)
		}
		path = filepath.Join(dir, name)
		if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
			if _, taken := s.own[path]; !taken {
				break
			}
		}
	}
	s.own[path] = [32]byte{} // reserve until written
	s.mu.Unlock()
	return path, s.write(path, doc.Bytes(), nil)
}

// Move writes doc as a new file in dir, under f's name (with a suffix if
// taken), and removes f's file, which must still hold f.Raw (spec 20.1:
// publish moves the file into the team's folder). It returns the new path.
func (s *Store) Move(f *File, dir string, doc *bp.Document) (string, error) {
	raw, err := os.ReadFile(f.Path)
	if err != nil {
		return "", err
	}
	if !bytes.Equal(raw, f.Raw) {
		return "", fsutil.ErrChanged
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path, err := s.CreateIn(dir, doc, strings.TrimSuffix(filepath.Base(f.Path), filepath.Ext(f.Path)))
	if err != nil {
		return "", err
	}
	if err := os.Remove(f.Path); err != nil {
		return path, fmt.Errorf("%s was written, but %s could not be removed: %w", path, f.Path, err)
	}
	s.Forget(f.Path)
	return path, nil
}

var reserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])$`)

// SafeName turns a suggested file name into a base name (without .md)
// that is valid on every platform and cannot leave the folder.
func SafeName(suggested string) string {
	n := suggested
	if i := strings.LastIndexAny(n, `/\`); i >= 0 {
		n = n[i+1:]
	}
	if strings.EqualFold(filepath.Ext(n), ".md") {
		n = n[:len(n)-3]
	}
	var b strings.Builder
	for _, r := range n {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' || r == '.':
			b.WriteRune(r)
		case r == ' ':
			b.WriteRune(' ')
		default:
			b.WriteRune('-')
		}
	}
	n = strings.Trim(b.String(), " .-")
	if len(n) > 100 {
		n = strings.TrimRight(n[:100], " .")
	}
	if n == "" || reserved.MatchString(strings.SplitN(n, ".", 2)[0]) {
		n = "blueprint-" + n
		n = strings.TrimRight(n, "-")
	}
	return n
}

// Lock serializes operations on one kalka_id. It waits up to wait and
// reports false if the id stayed busy.
func (s *Store) Lock(kalkaID string, wait time.Duration) (unlock func(), ok bool) {
	s.mu.Lock()
	ch := s.locks[kalkaID]
	if ch == nil {
		ch = make(chan struct{}, 1)
		s.locks[kalkaID] = ch
	}
	s.mu.Unlock()
	select {
	case ch <- struct{}{}:
		return func() { <-ch }, true
	case <-time.After(wait):
		return nil, false
	}
}

// Subscribe delivers folder events until cancel is called.
func (s *Store) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 32)
	s.mu.Lock()
	s.subs[ch] = struct{}{}
	s.mu.Unlock()
	return ch, func() {
		s.mu.Lock()
		delete(s.subs, ch)
		s.mu.Unlock()
	}
}

func (s *Store) publish(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for ch := range s.subs {
		select {
		case ch <- e:
		default:
		}
	}
}

// Watch follows changes in the folder until ctx ends. fsnotify is not
// recursive on Linux and macOS, so folders are added as they appear.
func (s *Store) Watch(ctx context.Context) error {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return err
	}
	defer w.Close()
	// Watch first, then scan, as for a new folder below: a file written
	// between Open's scan and this point is caught by the scan and
	// announced, and one written after it by the watch.
	for _, d := range dirsUnder(s.dir) {
		_ = w.Add(d)
	}
	s.scan(s.dir, nil, func(p string, external bool) {
		s.publish(Event{Path: p, External: external})
	})

	timers := map[string]*time.Timer{}
	fire := make(chan string, 64)
	defer func() {
		for _, t := range timers {
			t.Stop()
		}
	}()
	for {
		select {
		case <-ctx.Done():
			return nil
		case err, ok := <-w.Errors:
			if !ok {
				return nil
			}
			_ = err // overflow: a rescan on the next event catches up
		case ev, ok := <-w.Events:
			if !ok {
				return nil
			}
			name := filepath.Base(ev.Name)
			if st, err := os.Stat(ev.Name); err == nil && st.IsDir() {
				if !ignored(name, true) && ev.Has(fsnotify.Create) {
					// Watch first, then scan: a file written in between is
					// caught by one or the other. A folder copied or
					// unpacked in arrives with its files already inside,
					// so each is announced.
					for _, d := range dirsUnder(ev.Name) {
						_ = w.Add(d)
					}
					s.scan(ev.Name, nil, func(p string, external bool) {
						s.publish(Event{Path: p, External: external})
					})
					s.publish(Event{Path: ev.Name, External: true})
				}
				continue
			}
			if ignored(name, false) {
				// A removed folder: drop what was indexed below it.
				if ev.Has(fsnotify.Remove) || ev.Has(fsnotify.Rename) {
					s.dropBelow(ev.Name)
				}
				continue
			}
			p := ev.Name
			if t := timers[p]; t != nil {
				t.Reset(Debounce)
			} else {
				timers[p] = time.AfterFunc(Debounce, func() { fire <- p })
			}
		case p := <-fire:
			delete(timers, p)
			if changed, external := s.refresh(p); changed {
				_, err := os.Stat(p)
				s.publish(Event{Path: p, Removed: err != nil, External: external})
			}
		}
	}
}

func (s *Store) dropBelow(dir string) {
	prefix := dir + string(filepath.Separator)
	var gone []string
	s.mu.Lock()
	for p := range s.index {
		if strings.HasPrefix(p, prefix) {
			delete(s.index, p)
			gone = append(gone, p)
		}
	}
	s.mu.Unlock()
	for _, p := range gone {
		s.publish(Event{Path: p, Removed: true, External: true})
	}
}

// Forget re-reads path after kalka removed or moved it, so the index does
// not wait for the watcher.
func (s *Store) Forget(path string) {
	if changed, _ := s.refresh(path); changed {
		s.publish(Event{Path: path, Removed: true})
	}
}

// SetSnapshotZip says how new snapshot versions are written: one zip per
// document, or plain files. Readers accept both.
func (s *Store) SetSnapshotZip(on bool) { s.snapZip.Store(on) }

// SnapshotsOf is the snapshot store of the team folder named team (spec
// 6.19); Personal has none.
func (s *Store) SnapshotsOf(team string) (Snapshots, bool) {
	if team == "" || strings.EqualFold(team, PersonalDir) {
		return Snapshots{}, false
	}
	return Snapshots{Dir: SnapshotDir(filepath.Join(s.dir, team)), Zip: s.snapZip.Load()}, true
}

// SnapshotsAt is the snapshot store of the team folder at teamDir.
func (s *Store) SnapshotsAt(teamDir string) Snapshots {
	return Snapshots{Dir: SnapshotDir(teamDir), Zip: s.snapZip.Load()}
}

// snapsFor is the snapshot store and the kalka_id of the live document at
// path, when it lies in a team folder and has an id.
func (s *Store) snapsFor(live string, doc *bp.Document) (Snapshots, string, bool) {
	live, inside := s.Contains(live)
	if !inside {
		return Snapshots{}, "", false
	}
	rel, err := filepath.Rel(s.dir, live)
	if err != nil {
		return Snapshots{}, "", false
	}
	sn, ok := s.SnapshotsOf(ScopeOf(rel))
	if !ok {
		return Snapshots{}, "", false
	}
	id := ""
	if doc != nil {
		id = doc.KalkaID()
	} else {
		s.mu.Lock()
		if in := s.index[live]; in != nil {
			id = in.KalkaID
		}
		s.mu.Unlock()
		if id == "" {
			if raw, err := os.ReadFile(live); err == nil {
				if d, err := bp.Parse(raw); err == nil {
					id = d.KalkaID()
				}
			}
		}
	}
	return sn, id, id != ""
}

// SaveSnapshot keeps version v of the document at live, its plan only,
// under its team's .kalka/snapshots/ by kalka_id (spec 6.19). A version
// already kept with another plan is replaced: the caller passes only a
// release that counts.
func (s *Store) SaveSnapshot(live string, v int64, doc *bp.Document) error {
	sn, id, ok := s.snapsFor(live, doc)
	if !ok {
		return nil
	}
	raw, err := PlanOnly(doc)
	if err != nil {
		return err
	}
	return sn.Put(id, v, raw)
}

// Snapshots lists the versions kept of the document at live, ascending.
func (s *Store) Snapshots(live string) []int64 {
	sn, id, ok := s.snapsFor(live, nil)
	if !ok {
		return nil
	}
	return sn.Versions(id)
}

// Snapshot reads version v of the document at live.
func (s *Store) Snapshot(live string, v int64) (*bp.Document, error) {
	sn, id, ok := s.snapsFor(live, nil)
	if !ok {
		return nil, fmt.Errorf("version %d is not kept here", v)
	}
	raw, ok := sn.Get(id, v)
	if !ok {
		return nil, fmt.Errorf("version %d is not kept here", v)
	}
	return bp.Parse(raw)
}

// FindDomain lists the live documents of one domain of a team.
func (s *Store) FindDomain(team, domain string) []Info {
	var out []Info
	for _, in := range s.List() {
		if in.Team == team && in.Domain == domain {
			out = append(out, in)
		}
	}
	return out
}
