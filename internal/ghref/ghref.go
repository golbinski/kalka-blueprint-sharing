// Package ghref reads gh: references: what a payload names, which
// repository and commit the frontmatter gives for it, and the lines to show.
// The GitHub plugin and kalka's page in a browser both use it, so they say
// the same. Everything a document says is checked here before an address is
// built from it.
package ghref

import (
	"errors"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/golbinski/kalka/internal/refs"
)

const (
	// maxLines is the most lines a snippet shows.
	maxLines = 200
	// headLines is shown when a reference names no lines.
	headLines = 30
	// aroundLines is how many lines before and after the named ones go along.
	aroundLines = 3
)

var (
	repoRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{0,38}/[A-Za-z0-9._-]{1,100}$`)
	shaRe     = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	hostRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,252}(:[0-9]{1,5})?$`)
	segmentRe = regexp.MustCompile(`^[A-Za-z0-9._@+=,~ -]+$`)
	linesRe   = regexp.MustCompile(`^L([0-9]{1,7})(?:-L?([0-9]{1,7}))?$`)
	nameRe    = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)
)

// Source is the repository a group of references reads from: the
// top-level keys (name "") or an entry of repos.
type Source struct {
	// Name is the name a payload gives, "" for the top-level keys.
	Name string
	// Repo is owner/name, Base the commit to read at ("" when none is
	// named), Host a GitHub Enterprise host ("" for github.com).
	Repo, Base, Host string
	key              string // where its keys are, for messages: "" or "repos.<name>."
}

// IsRepo reports whether s is written owner/name.
func IsRepo(s string) bool { return repoRe.MatchString(s) }

// SplitName takes the repository name off a payload: "api:src/x.go"
// names api. A path segment cannot hold ':', so a payload whose text
// before the first ':' is not a name is left whole, and fails as a path.
func SplitName(p string) (name, rest string) {
	if n, r, ok := strings.Cut(p, ":"); ok && nameRe.MatchString(n) {
		return n, r
	}
	return "", p
}

// SourceOf reads the source of name from the frontmatter.
func SourceOf(fm map[string]any, name string) (Source, error) {
	src := Source{Name: name}
	keys := fm
	if name != "" {
		src.key = "repos." + name + "."
		repos, ok := fm["repos"].(map[string]any)
		if !ok {
			return src, fmt.Errorf("gh:%s: the frontmatter has no repos: map naming %s", name, name)
		}
		entry, ok := repos[name].(map[string]any)
		if !ok {
			var names []string
			for n := range repos {
				names = append(names, n)
			}
			sort.Strings(names)
			return src, fmt.Errorf("gh:%s: repos: has no entry %s (it has: %s)", name, name, strings.Join(names, ", "))
		}
		keys = entry
	}
	src.Repo, src.Base, src.Host = str(keys, "repo"), str(keys, "base_sha"), str(keys, "host")
	switch {
	case src.Repo == "" && name == "":
		return src, errors.New("the frontmatter has no repo: (owner/name)")
	case src.Repo == "":
		return src, fmt.Errorf("%srepo is missing (owner/name)", src.key)
	case !repoRe.MatchString(src.Repo):
		return src, fmt.Errorf("%srepo %q is not owner/name", src.key, src.Repo)
	case src.Base != "" && !shaRe.MatchString(src.Base):
		return src, fmt.Errorf("%sbase_sha %q is not a commit hash", src.key, src.Base)
	case src.Host != "" && !hostRe.MatchString(src.Host):
		return src, fmt.Errorf("%shost %q is not a host name", src.key, src.Host)
	}
	return src, nil
}

func str(fm map[string]any, k string) string {
	v, ok := fm[k]
	if !ok || v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// Target is a parsed gh: payload.
type Target struct {
	Path     string
	From, To int // 0 when the reference names no lines
}

// ParsePayload reads [<name>:]<path>[#L<a>[-L<b>]] without its name.
func ParsePayload(p string) (Target, error) {
	file, frag, _ := strings.Cut(p, "#")
	var t Target
	if file == "" || len(file) > 400 || strings.HasPrefix(file, "/") || strings.HasSuffix(file, "/") {
		return t, errors.New("expected gh:[<name>:]<path>[#L<a>[-L<b>]] with a path relative to the repository")
	}
	if err := CheckPath(file); err != nil {
		return t, err
	}
	t.Path = file
	if frag != "" {
		m := linesRe.FindStringSubmatch(frag)
		if m == nil {
			return t, fmt.Errorf("line range %q: expected L<a> or L<a>-L<b>", frag)
		}
		t.From, _ = strconv.Atoi(m[1])
		t.To = t.From
		if m[2] != "" {
			t.To, _ = strconv.Atoi(m[2])
		}
		if t.From < 1 || t.To < t.From {
			return t, fmt.Errorf("line range %q is empty", frag)
		}
	}
	return t, nil
}

// CheckPath refuses a path with a segment that leaves the repository or
// has characters no source file needs.
func CheckPath(p string) error {
	for _, s := range strings.Split(p, "/") {
		if s == "." || s == ".." || !segmentRe.MatchString(s) {
			return fmt.Errorf("path segment %q is not allowed", s)
		}
	}
	return nil
}

// EscapePath is a path for a URL, its slashes kept.
func EscapePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}

// Cut takes the referenced lines from a file.
func Cut(body []byte, t Target) (*refs.Snippet, []refs.Warning) {
	text := strings.ReplaceAll(string(body), "\r\n", "\n")
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	var warns []refs.Warning
	from, to := t.From, t.To
	if from == 0 {
		from, to = 1, min(len(lines), headLines)
	}
	if from > len(lines) {
		return &refs.Snippet{StartLine: from}, []refs.Warning{{Text: fmt.Sprintf("the file has only %d lines", len(lines))}}
	}
	if to > len(lines) {
		warns = append(warns, refs.Warning{Text: fmt.Sprintf("the file has only %d lines", len(lines))})
		to = len(lines)
	}
	if to-from+1 > maxLines {
		to = from + maxLines - 1
	}
	join := func(l []string) string {
		if len(l) == 0 {
			return ""
		}
		return strings.Join(l, "\n") + "\n"
	}
	s := &refs.Snippet{StartLine: from, Text: join(lines[from-1 : to])}
	if t.From > 0 {
		s.Before = join(lines[max(0, from-1-aroundLines) : from-1])
		s.After = join(lines[to:min(len(lines), to+aroundLines)])
	}
	return s, warns
}

// langs are the languages the page can highlight, by file extension.
var langs = map[string]string{
	".go": "go", ".py": "python", ".js": "javascript", ".ts": "typescript", ".tsx": "tsx", ".jsx": "jsx",
	".java": "java", ".kt": "kotlin", ".rb": "ruby", ".rs": "rust", ".c": "c", ".h": "c", ".cc": "cpp",
	".cpp": "cpp", ".cs": "csharp", ".php": "php", ".sh": "bash", ".sql": "sql", ".yaml": "yaml",
	".yml": "yaml", ".json": "json", ".md": "markdown", ".toml": "toml", ".swift": "swift", ".scala": "scala",
}

// Show is the answer for lines of a file, read at the commit or branch at.
func (s Source) Show(ref string, t Target, at string, file []byte) refs.Result {
	res := refs.Result{Ref: ref, OK: true, Title: s.title(t), URL: s.url("blob", at, t)}
	res.Snippet, res.Warnings = Cut(file, t)
	res.Snippet.Lang = langs[strings.ToLower(path.Ext(t.Path))]
	if t.From > 0 && t.From == t.To {
		res.Title += fmt.Sprintf(" · L%d", t.From)
		res.URL += fmt.Sprintf("#L%d", t.From)
	} else if t.From > 0 {
		res.Title += fmt.Sprintf(" · L%d–%d", t.From, t.To)
		res.URL += fmt.Sprintf("#L%d-L%d", t.From, t.To)
	}
	return res
}

// ShowFolder is the answer for a folder.
func (s Source) ShowFolder(ref string, t Target, at string) refs.Result {
	return refs.Result{Ref: ref, OK: true, Title: s.title(t) + "/", URL: s.url("tree", at, t)}
}

func (s Source) title(t Target) string {
	if s.Name != "" {
		return s.Name + ": " + t.Path
	}
	return t.Path
}

func (s Source) url(kind, at string, t Target) string {
	web := "github.com"
	if s.Host != "" {
		web = s.Host
	}
	return "https://" + web + "/" + s.Repo + "/" + kind + "/" + url.PathEscape(at) + "/" + EscapePath(t.Path)
}

// Resolve groups the references by the repository their payload names and
// answers each group with one, the groups in parallel. The payloads one
// gets no longer carry the name.
func Resolve(frontmatter map[string]any, in []refs.Ref, one func(Source, []refs.Ref) []refs.Result) []refs.Result {
	out := make([]refs.Result, len(in))
	groups := map[string][]int{}
	var order []string
	for i, r := range in {
		name, _ := SplitName(r.Payload)
		if _, ok := groups[name]; !ok {
			order = append(order, name)
		}
		groups[name] = append(groups[name], i)
	}
	var wg sync.WaitGroup
	for _, name := range order {
		idx := groups[name]
		part := make([]refs.Ref, len(idx))
		for j, i := range idx {
			_, rest := SplitName(in[i].Payload)
			part[j] = refs.Ref{Ref: in[i].Ref, Payload: rest}
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			var res []refs.Result
			if src, err := SourceOf(frontmatter, name); err != nil {
				res = Fail(part, err.Error())
			} else {
				res = one(src, part)
			}
			for j, i := range idx {
				out[i] = res[j]
			}
		}()
	}
	wg.Wait()
	return out
}

// Fail answers every reference with one error.
func Fail(in []refs.Ref, msg string) []refs.Result {
	out := make([]refs.Result, len(in))
	for i, r := range in {
		out[i] = refs.Result{Ref: r.Ref, Error: msg}
	}
	return out
}
