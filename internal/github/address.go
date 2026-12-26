// Package github reads a folder of plans, and the lines of code they point
// to, from a repository on GitHub. It asks through a Client, so kalka's page
// in a browser asks as a visitor and `kalka view` with the login of the gh
// program. What a link says is checked here before an address is built from
// it.
package github

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"strings"

	"github.com/golbinski/kalka/internal/ghref"
)

// Address is a folder or a file of a repository on github.com. Its parts
// are checked: make one with FromQuery or ParseURL.
type Address struct {
	// Repo is owner/name.
	Repo string
	// Ref is a branch, a tag or a commit; "" is the default branch.
	Ref string
	// Path is the folder or the file, without slashes at its ends; "" is
	// the root of the repository.
	Path string
}

var errNoAddress = errors.New("this is not an address of a repository on GitHub: it looks like https://github.com/<owner>/<name>, with /tree/<ref>/<path> for a folder in it")

// IsAddress reports whether s is written as an address on GitHub rather
// than as a folder of this computer.
func IsAddress(s string) bool {
	s = strings.ToLower(s)
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "github.com/") || strings.HasPrefix(s, "www.github.com/")
}

// ParseURL reads what people copy from the address bar of a repository:
// its own address, that of a folder (/tree/<ref>/<path>) or of a file
// (/blob/<ref>/<path>). A ref can contain a slash, and the address does not
// say where it ends: the first part is taken, and Read tries longer ones.
func ParseURL(s string) (Address, error) {
	s = strings.TrimSpace(s)
	if i := strings.Index(s, "://"); i < 0 {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "https" && u.Scheme != "http" || u.User != nil {
		return Address{}, errNoAddress
	}
	if h := strings.ToLower(u.Host); h != "github.com" && h != "www.github.com" {
		return Address{}, errNoAddress
	}
	p := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(p) < 2 {
		return Address{}, errNoAddress
	}
	a := Address{Repo: p[0] + "/" + strings.TrimSuffix(p[1], ".git")}
	if len(p) > 2 {
		if len(p) < 4 || p[2] != "tree" && p[2] != "blob" {
			return Address{}, errNoAddress
		}
		a.Ref, a.Path = p[3], strings.Join(p[4:], "/")
	}
	return a, a.check()
}

// FromQuery reads the address of kalka's page: ?repo=, path= and ref=.
func FromQuery(q url.Values) (Address, error) {
	a := Address{Repo: q.Get("repo"), Ref: q.Get("ref"), Path: strings.Trim(q.Get("path"), "/")}
	return a, a.check()
}

// Query is the address as FromQuery reads it, its slashes left readable.
func (a Address) Query() string {
	esc := func(s string) string { return strings.ReplaceAll(url.QueryEscape(s), "%2F", "/") }
	q := "?repo=" + esc(a.Repo)
	if a.Path != "" {
		q += "&path=" + esc(a.Path)
	}
	if a.Ref != "" {
		q += "&ref=" + esc(a.Ref)
	}
	return q
}

// URL is the address on GitHub.
func (a Address) URL() string {
	s := "https://github.com/" + a.Repo
	if a.Ref == "" && a.Path == "" {
		return s
	}
	ref := a.Ref
	if ref == "" {
		ref = "HEAD"
	}
	kind := "/tree/"
	if isMarkdown(a.Path) {
		kind = "/blob/"
	}
	s += kind + ghref.EscapePath(ref)
	if a.Path != "" {
		s += "/" + ghref.EscapePath(a.Path)
	}
	return s
}

// String names it for a message: samples/seastar in golbinski/kalka.
func (a Address) String() string {
	if a.Path == "" {
		return a.Repo
	}
	return a.Path + " in " + a.Repo
}

func isMarkdown(p string) bool { return path.Ext(p) == ".md" }

// check refuses what a repository, a ref or a path cannot be, before any
// address is built from it: a link's author chose them.
func (a Address) check() error {
	if !ghref.IsRepo(a.Repo) || strings.HasSuffix(a.Repo, "/.") || strings.HasSuffix(a.Repo, "/..") {
		return fmt.Errorf("%q is not a repository: it is written owner/name", a.Repo)
	}
	if a.Ref != "" && (len(a.Ref) > 250 || ghref.CheckPath(a.Ref) != nil) {
		return fmt.Errorf("%q is not a branch, a tag or a commit", a.Ref)
	}
	if a.Path != "" && (len(a.Path) > 400 || ghref.CheckPath(a.Path) != nil) {
		return fmt.Errorf("%q is not a path in a repository", a.Path)
	}
	return nil
}

// FolderName is what the project is called: the folder's name, or the
// repository's.
func FolderName(a Address) string {
	s := a.Path
	if strings.HasSuffix(s, ".md") {
		s = strings.TrimSuffix(path.Dir("/"+s), "/")
	}
	if s == "" {
		s = a.Repo
	}
	return path.Base(s)
}
