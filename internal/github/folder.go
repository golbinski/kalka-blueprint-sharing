package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/ghref"
)

const (
	// MaxFiles is the most Markdown files read of a folder.
	MaxFiles = 400
	// atOnce is how many files are asked for at a time.
	atOnce = 6
	// longerRefs is how many longer refs are tried when the first part of
	// an address is none.
	longerRefs = 6
)

// Folder is a folder of a repository, read into one of this computer.
type Folder struct {
	// Address is the folder's, its Ref the commit that was read.
	Address Address
	// File is the file the address named, relative to the folder.
	File string
	// Left are the files that were left out, each with the reason, and
	// Truncated says that GitHub did not list them all.
	Left      []string
	Truncated bool
}

// Kinds of Error.
const (
	NotFound    = "not-found"
	Limit       = "limit"
	NoPlans     = "no-plans"
	Unreachable = "unreachable"
	Refused     = "refused"
)

// Error is why a folder could not be read.
type Error struct {
	Kind    string
	Address Address
	// What was not found, or not answered as expected.
	What string
	// Until is when a limit ends, if GitHub said.
	Until time.Time
	// SignedIn: it was asked with a login.
	SignedIn bool
}

// Error is what `kalka view` says.
func (e *Error) Error() string {
	if e.Kind == NotFound {
		if e.SignedIn {
			return e.What + " does not exist, or your gh login cannot see it"
		}
		return e.What + " does not exist, or it is private: to read a private repository, sign in with gh auth login"
	}
	if e.Kind == Limit && !e.SignedIn {
		return "GitHub's limit for visitors who are not signed in is reached: sign in with gh auth login, or try again " + e.when()
	}
	return strings.TrimSuffix(e.Page(), ".")
}

// Page is what the page in the browser says.
func (e *Error) Page() string {
	switch e.Kind {
	case NotFound:
		return e.What + " does not exist, or it is private. If it is private, open it on your machine: kalka view " + e.Address.URL()
	case Limit:
		return "GitHub's limit for visitors who are not signed in is reached. Try again " + e.when() + "."
	case NoPlans:
		return "There are no plans of kalka in " + e.Address.String() + "."
	case Unreachable:
		return "GitHub could not be reached. Check your connection and try again."
	}
	return e.What + ". Try again later."
}

func (e *Error) when() string {
	if e.Until.IsZero() {
		return "in an hour"
	}
	return "after " + e.Until.Local().Format("15:04")
}

// Empty is the error of a folder that holds no document of kalka.
func (f *Folder) Empty() *Error { return &Error{Kind: NoPlans, Address: f.Address} }

// Source is the folder as the page names it.
func (f *Folder) Source() core.ProjectSource {
	return core.ProjectSource{Repo: f.Address.Repo, Path: f.Address.Path, Commit: f.Address.Ref, URL: f.Address.URL(), Left: f.Left, Truncated: f.Truncated}
}

var commitRe = regexp.MustCompile(`^[0-9a-f]{40}$`)

// Read reads the Markdown files of the folder at a into dir, which must be
// empty, all of them at one commit. An address that names a file reads the
// folder it lies in. It asks the API twice, or once when Ref is a commit.
func Read(ctx context.Context, c Client, a Address, dir string) (*Folder, error) {
	r := reader{c: c, asked: a}
	_, r.signedIn = c.(Login)
	a, err := r.commit(ctx, a)
	if err != nil {
		return nil, err
	}
	r.found = a
	f := &Folder{Address: a}
	if isMarkdown(a.Path) {
		f.File = path.Base(a.Path)
		f.Address.Path = strings.TrimPrefix(path.Dir("/"+a.Path), "/")
	}
	names, err := r.list(ctx, f)
	if err != nil {
		return nil, err
	}
	if err := r.files(ctx, f.Address, names, dir); err != nil {
		return nil, err
	}
	// Which file came first says nothing: they are one commit.
	now := time.Now()
	for _, n := range names {
		if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(n)), now, now); err != nil {
			return nil, err
		}
	}
	return f, nil
}

type reader struct {
	c     Client
	asked Address
	// found is asked with the ref and the path told apart.
	found    Address
	signedIn bool
}

func (r reader) fail(kind, what string) *Error {
	return &Error{Kind: kind, Address: r.asked, What: what, SignedIn: r.signedIn}
}

// answer sorts out the answers that end the reading; missing says what a
// 404 did not find.
func (r reader) answer(a Answer, err error, missing string) error {
	switch {
	case err != nil:
		if r.signedIn {
			return err // gh says what is wrong with it
		}
		return r.fail(Unreachable, "")
	case a.Status == 200:
		return nil
	case a.Status == 404 || a.Status == 422:
		return r.fail(NotFound, missing)
	case a.Status == 403 || a.Status == 429:
		e := r.fail(Limit, "")
		e.Until = a.Reset
		return e
	case a.Status == 409:
		return r.fail(NoPlans, "") // a repository without a commit
	}
	return r.fail(Refused, fmt.Sprintf("GitHub answered %d for %s", a.Status, r.asked.Repo))
}

// commit finds the commit of the address. When the ref is none, parts of
// the path are added to it one by one: a branch can be called a/b.
func (r reader) commit(ctx context.Context, a Address) (Address, error) {
	if commitRe.MatchString(a.Ref) {
		return a, nil
	}
	ref := a.Ref
	if ref == "" {
		ref = "HEAD"
	}
	rest := a.Path
	var first error
	for range longerRefs {
		got, err := r.c.API(ctx, "repos/"+a.Repo+"/commits/"+url.PathEscape(ref), "application/vnd.github.sha")
		missing := a.Repo
		if err == nil && got.Status == 422 {
			missing = "The branch, tag or commit " + a.Ref + " in " + a.Repo
		}
		err = r.answer(got, err, missing)
		sha := strings.TrimSpace(string(got.Body))
		if err == nil && !commitRe.MatchString(sha) {
			err = r.fail(Refused, "GitHub did not name a commit for "+a.Repo)
		}
		if err == nil {
			a.Ref, a.Path = sha, rest
			return a, nil
		}
		if first == nil {
			first = err
		}
		part, tail, _ := strings.Cut(rest, "/")
		if got.Status != 422 || part == "" {
			break
		}
		ref, rest = ref+"/"+part, tail
	}
	return a, first
}

// list names the Markdown files of the folder and says which it leaves out.
func (r reader) list(ctx context.Context, f *Folder) ([]string, error) {
	a := f.Address
	got, err := r.c.API(ctx, "repos/"+a.Repo+"/git/trees/"+a.Ref+":"+ghref.EscapePath(a.Path)+"?recursive=1", "")
	if err := r.answer(got, err, r.found.String()); err != nil {
		return nil, err
	}
	var tree struct {
		Truncated bool `json:"truncated"`
		Tree      []struct {
			Path string `json:"path"`
			Mode string `json:"mode"`
			Type string `json:"type"`
			Size int64  `json:"size"`
		} `json:"tree"`
	}
	if json.Unmarshal(got.Body, &tree) != nil {
		return nil, r.fail(Refused, "GitHub's list of files of "+a.Repo+" could not be read")
	}
	f.Truncated = tree.Truncated
	var names []string
	found := f.File == ""
	for _, t := range tree.Tree {
		// A link of the file system (mode 120000) is not a document.
		if t.Type != "blob" || t.Mode == "120000" || !isMarkdown(t.Path) {
			continue
		}
		switch {
		case !filepath.IsLocal(filepath.FromSlash(t.Path)):
			f.Left = append(f.Left, t.Path+": this name cannot be written here")
		case t.Size > bp.MaxFile:
			f.Left = append(f.Left, fmt.Sprintf("%s: larger than %d MB", t.Path, bp.MaxFile>>20))
		default:
			names = append(names, t.Path)
			found = found || t.Path == f.File
		}
	}
	if !found {
		return nil, r.fail(NotFound, r.asked.String())
	}
	if len(names) > MaxFiles {
		// The named file is read in any case.
		if i := slices.Index(names, f.File); i >= MaxFiles {
			names = slices.Insert(slices.Delete(names, i, i+1), 0, f.File)
		}
		for _, n := range names[MaxFiles:] {
			f.Left = append(f.Left, fmt.Sprintf("%s: only %d files are read", n, MaxFiles))
		}
		names = names[:MaxFiles]
	}
	return names, nil
}

// files reads them into dir. One that fails fails them all: a folder with a
// plan missing would look whole.
func (r reader) files(ctx context.Context, a Address, names []string, dir string) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	var once sync.Once
	var failed error
	next := make(chan string)
	for range atOnce {
		wg.Go(func() {
			for n := range next {
				if err := r.file(ctx, a, n, dir); err != nil {
					once.Do(func() { failed = err; cancel() })
				}
			}
		})
	}
	for _, n := range names {
		next <- n
	}
	close(next)
	wg.Wait()
	return failed
}

func (r reader) file(ctx context.Context, a Address, name, dir string) error {
	if ctx.Err() != nil {
		return r.fail(Unreachable, "") // or another file failed first, and is told
	}
	got, err := r.c.File(ctx, a.Repo, a.Ref, path.Join(a.Path, name))
	if err := r.answer(got, err, name+" in "+a.String()); err != nil {
		return err
	}
	dst := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, got.Body, 0o644)
}
