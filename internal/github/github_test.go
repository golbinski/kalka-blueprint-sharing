package github

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/golbinski/kalka/internal/refs"
)

const commit = "3f9c2a1aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

// host answers as api.github.com and raw.githubusercontent.com do, and
// records what was asked.
type host struct {
	mu      sync.Mutex
	asked   []string
	headers []http.Header
	api     map[string]string // path?query -> "status body"
	raw     map[string]string
}

func (h *host) client(t *testing.T) Visitor {
	t.Helper()
	serve := func(kind string, from map[string]string) string {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			key := strings.TrimPrefix(r.URL.EscapedPath(), "/")
			if r.URL.RawQuery != "" {
				key += "?" + r.URL.RawQuery
			}
			h.mu.Lock()
			h.asked = append(h.asked, kind+" "+key)
			if kind == "raw" {
				h.headers = append(h.headers, r.Header)
			}
			h.mu.Unlock()
			a, ok := from[key]
			if !ok {
				a = "404 "
			}
			var st int
			fmt.Sscanf(a, "%d", &st)
			if st == 429 {
				w.Header().Set("X-Ratelimit-Reset", "1798307428")
			}
			w.WriteHeader(st)
			_, body, _ := strings.Cut(a, " ")
			fmt.Fprint(w, body)
		}))
		t.Cleanup(s.Close)
		return s.URL
	}
	return Visitor{Fetch: HTTP, APIBase: serve("api", h.api), RawBase: serve("raw", h.raw)}
}

func blob(path string, size int) string {
	return fmt.Sprintf(`{"path":%q,"mode":"100644","type":"blob","size":%d}`, path, size)
}

func tree(entries ...string) string { return `200 {"tree":[` + strings.Join(entries, ",") + `]}` }

func plansHost() *host {
	return &host{api: map[string]string{
		"repos/org/svc/commits/HEAD":                              "200 " + commit,
		"repos/org/svc/commits/fix":                               "422 {}",
		"repos/org/svc/commits/fix%2Fholds":                       "200 " + commit + "\n",
		"repos/org/svc/commits/nope":                              "422 {}",
		"repos/org/svc/commits/nope%2Fdocs":                       "422 {}",
		"repos/org/svc/commits/nope%2Fdocs%2Fplans":               "422 {}",
		"repos/org/busy/commits/HEAD":                             "429 {}",
		"repos/org/empty/commits/HEAD":                            "409 {}",
		"repos/org/odd/commits/HEAD":                              "500 {}",
		"repos/org/svc/git/trees/" + commit + ":?recursive=1":     tree(blob("README.md", 3)),
		"repos/org/svc/git/trees/" + commit + ":docs?recursive=1": tree(blob("plans/hold.md", 3)),
		"repos/org/svc/git/trees/" + commit + ":code?recursive=1": "422 {}",
		"repos/org/svc/git/trees/" + commit + ":gone?recursive=1": tree(blob("lost.md", 3)),
		"repos/org/svc/git/trees/" + commit + ":docs/plans?recursive=1": strings.Replace(tree(blob("hold.md", 3), blob("deep/loan (new).md", 3), blob("main.go", 3), blob("huge.md", 3<<20), blob("../out.md", 3),
			`{"path":"link.md","mode":"120000","type":"blob","size":3}`, `{"path":"x.md","mode":"040000","type":"tree"}`), `{"tree"`, `{"truncated":true,"tree"`, 1),
	}, raw: map[string]string{
		"org/svc/" + commit + "/docs/plans/hold.md":                  "200 # Hold",
		"org/svc/" + commit + "/docs/plans/deep/loan%20%28new%29.md": "200 # Loan",
		"org/svc/" + commit + "/README.md":                           "200 # Svc",
	}}
}

func files(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, _ error) error {
		if !d.IsDir() {
			rel, _ := filepath.Rel(dir, p)
			raw, _ := os.ReadFile(p)
			out = append(out, filepath.ToSlash(rel)+"="+string(raw))
		}
		return nil
	})
	slices.Sort(out)
	return strings.Join(out, " ")
}

// A folder is read at one commit with two questions to the API; only its
// Markdown files, and what is left out is named.
//
// kalka: kalka.projects#left-out-is-named
func TestReadFolder(t *testing.T) {
	h := plansHost()
	c := h.client(t)
	dir := t.TempDir()
	f, err := Read(context.Background(), c, Address{Repo: "org/svc", Path: "docs/plans"}, dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := files(t, dir); got != "deep/loan (new).md=# Loan hold.md=# Hold" {
		t.Errorf("files %s", got)
	}
	if f.Address != (Address{Repo: "org/svc", Ref: commit, Path: "docs/plans"}) || f.File != "" || !f.Truncated {
		t.Errorf("%+v", f)
	}
	if got := strings.Join(f.Left, "; "); got != "huge.md: larger than 2 MB; ../out.md: this name cannot be written here" {
		t.Errorf("left out %q", got)
	}
	api := slices.DeleteFunc(slices.Clone(h.asked), func(s string) bool { return !strings.HasPrefix(s, "api ") })
	if len(api) != 2 || len(h.asked) != 4 {
		t.Errorf("asked %q", h.asked)
	}
	for _, hd := range h.headers {
		for k := range hd {
			if k != "User-Agent" && k != "Accept-Encoding" { // Go's own; a browser sends neither
				t.Errorf("header %s to the host of the files", k)
			}
		}
	}

	// A full commit needs no question of its own.
	h.asked = nil
	if _, err := Read(context.Background(), c, Address{Repo: "org/svc", Ref: commit}, t.TempDir()); err != nil || len(h.asked) != 2 {
		t.Errorf("%v %q", err, h.asked)
	}

	// A file: its folder is read, and the file is named.
	dir = t.TempDir()
	f, err = Read(context.Background(), c, Address{Repo: "org/svc", Path: "docs/plans/hold.md"}, dir)
	if err != nil || f.File != "hold.md" || f.Address.Path != "docs/plans" || !strings.Contains(files(t, dir), "loan (new)") {
		t.Errorf("%v %+v", err, f)
	}
}

// A branch can be called fix/holds, and the address does not say where it
// ends.
func TestReadRefWithSlash(t *testing.T) {
	h := plansHost()
	c := h.client(t)
	a, err := ParseURL("https://github.com/org/svc/tree/fix/holds/docs/plans")
	if err != nil || a != (Address{Repo: "org/svc", Ref: "fix", Path: "holds/docs/plans"}) {
		t.Fatalf("%v %+v", err, a)
	}
	if _, err := Read(context.Background(), c, Address{Repo: "org/svc", Ref: "fix", Path: "holds/none"}, t.TempDir()); err == nil || !strings.HasPrefix(err.Error(), "none in org/svc does not exist") {
		t.Errorf("%v", err)
	}
	f, err := Read(context.Background(), c, a, t.TempDir())
	if err != nil || f.Address != (Address{Repo: "org/svc", Ref: commit, Path: "docs/plans"}) {
		t.Fatalf("%v %+v", err, f)
	}
}

func TestReadErrors(t *testing.T) {
	c := plansHost().client(t)
	for _, x := range []struct {
		a          Address
		kind       string
		page, says string
	}{
		{Address{Repo: "org/secret"}, NotFound, "org/secret does not exist, or it is private. If it is private, open it on your machine: kalka view https://github.com/org/secret",
			"org/secret does not exist, or it is private: to read a private repository, sign in with gh auth login"},
		{Address{Repo: "org/svc", Ref: "nope", Path: "docs/plans"}, NotFound, "The branch, tag or commit nope in org/svc does not exist", "The branch, tag or commit nope in org/svc does not exist"},
		{Address{Repo: "org/svc", Path: "docs/none"}, NotFound, "docs/none in org/svc does not exist", "docs/none in org/svc does not exist"},
		{Address{Repo: "org/svc", Path: "code"}, NotFound, "code in org/svc does not exist", ""},
		{Address{Repo: "org/svc", Path: "docs/plans/none.md"}, NotFound, "docs/plans/none.md in org/svc does not exist", ""},
		{Address{Repo: "org/svc", Path: "gone"}, NotFound, "lost.md in gone in org/svc does not exist", ""},
		{Address{Repo: "org/busy"}, Limit, "GitHub's limit for visitors who are not signed in is reached. Try again after ", "sign in with gh auth login, or try again after "},
		{Address{Repo: "org/empty"}, NoPlans, "There are no plans of kalka in org/empty.", "There are no plans of kalka in org/empty"},
		{Address{Repo: "org/odd"}, Refused, "GitHub answered 500 for org/odd. Try again later.", ""},
	} {
		dir := t.TempDir()
		_, err := Read(context.Background(), c, x.a, dir)
		var e *Error
		if !errors.As(err, &e) || e.Kind != x.kind || !strings.Contains(e.Page(), x.page) || !strings.Contains(e.Error(), x.says) {
			t.Errorf("%v: %v\n%+v", x.a, err, e)
		}
	}
	var e *Error
	if _, err := Read(context.Background(), Visitor{Fetch: HTTP, APIBase: "http://127.0.0.1:1"}, Address{Repo: "org/svc"}, t.TempDir()); !errors.As(err, &e) || e.Kind != Unreachable {
		t.Errorf("%v", err)
	}
}

// An address is made of checked parts only: whoever wrote the link chose
// them.
//
// kalka: kalka.projects#only-checked-parts
func TestAddress(t *testing.T) {
	for in, want := range map[string]Address{
		"https://github.com/org/svc":                                 {Repo: "org/svc"},
		" github.com/org/svc/ ":                                      {Repo: "org/svc"},
		"https://github.com/org/svc.git":                             {Repo: "org/svc"},
		"https://www.github.com/org/svc/tree/main":                   {Repo: "org/svc", Ref: "main"},
		"https://github.com/org/svc/tree/main/docs/my%20plans?x=1#y": {Repo: "org/svc", Ref: "main", Path: "docs/my plans"},
		"https://github.com/org/svc/blob/v1.2/docs/a.md":             {Repo: "org/svc", Ref: "v1.2", Path: "docs/a.md"},
	} {
		got, err := ParseURL(in)
		if err != nil || got != want {
			t.Errorf("%q: %+v %v", in, got, err)
		}
		q, _ := url.ParseQuery(strings.TrimPrefix(got.Query(), "?"))
		if back, err := FromQuery(q); err != nil || back != got {
			t.Errorf("%s: %+v %v", got.Query(), back, err)
		}
	}
	for _, in := range []string{"", "org", "https://gitlab.com/org/svc", "https://github.com/org", "https://github.com/org/svc/issues/4", "https://github.com/org/svc/tree",
		"https://me:pw@github.com/org/svc", "javascript:alert(1)", "https://github.com.evil.example/org/svc", "file:///etc/passwd", "https://github.com/org/svc/tree/main/../../x",
		"https://github.com/org/%2e%2e/tree/main"} {
		if a, err := ParseURL(in); err == nil {
			t.Errorf("%q accepted: %+v", in, a)
		}
	}
	for _, q := range []string{"", "repo=org", "repo=org/svc/x", "repo=-org/svc", "repo=org/svc&ref=a..b/../c", "repo=org/svc&ref=a?b", "repo=org/svc&path=../x", "repo=org/svc&path=a//b",
		"repo=org/svc&path=a%23b", "repo=org/svc&ref=a%0Ab", "repo=org/..", "repo=org/svc&path=" + strings.Repeat("a", 500)} {
		v, _ := url.ParseQuery(q)
		if a, err := FromQuery(v); err == nil {
			t.Errorf("%q accepted: %+v", q, a)
		}
	}
	if u := (Address{Repo: "org/svc", Ref: "fix/a", Path: "my plans/a.md"}).URL(); u != "https://github.com/org/svc/blob/fix/a/my%20plans/a.md" {
		t.Error(u)
	}
}

// A host that never answers ends with the time given, and says so.
func TestReadTakesTooLong(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	for _, silent := range []string{"api", "raw"} {
		c := plansHost().client(t)
		answer := c.Fetch
		c.Fetch = func(ctx context.Context, address, accept string, limit int64) (Answer, error) {
			if silent == "api" || strings.HasPrefix(address, c.RawBase) {
				<-ctx.Done()
				return Answer{}, ctx.Err()
			}
			return answer(context.Background(), address, accept, limit)
		}
		_, err := Read(ctx, c, Address{Repo: "org/svc", Path: "docs/plans"}, t.TempDir())
		var e *Error
		if !errors.As(err, &e) || e.Kind != Unreachable {
			t.Errorf("%s: %v", silent, err)
		}
	}
}

func TestTooManyFiles(t *testing.T) {
	h := plansHost()
	var all []string
	for i := range MaxFiles + 2 {
		n := fmt.Sprintf("p%03d.md", i)
		all = append(all, blob(n, 1))
		h.raw["org/svc/"+commit+"/many/"+n] = "200 x"
	}
	h.api["repos/org/svc/git/trees/"+commit+":many?recursive=1"] = tree(all...)
	dir := t.TempDir()
	last := fmt.Sprintf("p%03d.md", MaxFiles+1)
	f, err := Read(context.Background(), h.client(t), Address{Repo: "org/svc", Path: "many/" + last}, dir)
	if err != nil || len(f.Left) != 2 || !strings.Contains(f.Left[0], "only 400 files are read") {
		t.Fatalf("%v %+v", err, f)
	}
	if _, err := os.Stat(filepath.Join(dir, last)); err != nil {
		t.Error("the file the address names was left out")
	}
}

func TestLines(t *testing.T) {
	h := &host{raw: map[string]string{
		"org/svc/3f9c2a1/src/a.go": "200 one\ntwo\nthree\n",
		"org/svc/HEAD/src/a.go":    "200 new\n",
		"org/lib/abcdef0/b.py":     "200 x = 1\n",
	}}
	l := &Lines{Client: h.client(t)}
	ask := func(fm map[string]any, payloads ...string) []refs.Result {
		var in []refs.Ref
		for _, p := range payloads {
			in = append(in, refs.Ref{Ref: "gh:" + p, Payload: p})
		}
		return l.Resolve(context.Background(), "gh", fm, in)
	}
	fm := map[string]any{"repo": "org/svc", "base_sha": "3f9c2a1", "repos": map[string]any{
		"lib": map[string]any{"repo": "org/lib", "base_sha": "abcdef0"}, "inner": map[string]any{"repo": "org/x", "host": "git.example.org"}}}
	r := ask(fm, "src/a.go#L2-L3", "src/a.go#L1", "src/none.go", "lib:b.py", "inner:c.go", "../x")
	if !r[0].OK || r[0].Snippet.Text != "two\nthree\n" || r[0].Status != "at 3f9c2a1" || r[0].Title != "src/a.go · L2–3" || r[0].URL != "https://github.com/org/svc/blob/3f9c2a1/src/a.go#L2-L3" || len(r[0].Warnings) != 0 {
		t.Errorf("%+v", r[0])
	}
	if !r[1].OK || !r[3].OK || r[3].Title != "lib: b.py" {
		t.Errorf("%+v %+v", r[1], r[3])
	}
	if r[2].OK || !strings.Contains(r[2].Error, "or the repository is private") || r[4].OK || !strings.Contains(r[4].Error, "git.example.org") || r[5].OK {
		t.Errorf("%+v %+v %+v", r[2], r[4], r[5])
	}
	ask(fm, "src/a.go#L3")
	n := 0
	for _, a := range h.asked {
		if strings.HasPrefix(a, "api ") {
			t.Errorf("asked the API: %s", a)
		}
		if strings.HasSuffix(a, "3f9c2a1/src/a.go") {
			n++
		}
	}
	if n != 1 {
		t.Errorf("the file was read %d times", n)
	}
	b := ask(map[string]any{"repo": "org/svc"}, "src/a.go")[0]
	if !b.OK || b.Status != "on the default branch" || len(b.Warnings) != 1 || !strings.Contains(b.Warnings[0].Text, "no base_sha") {
		t.Errorf("%+v", b)
	}
	if _, err := l.Find("jira"); err == nil {
		t.Error("jira: is opened")
	}
}
