package daemon

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/store"
)

// projectFolder copies the sample library into a temporary project
// folder, with a README beside it that is no kalka document and a plan
// whose only key is its domain pin.
func projectFolder(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	src := filepath.Join("..", "..", "samples", "library")
	ents, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range ents {
		raw, _ := os.ReadFile(filepath.Join(src, e.Name()))
		os.WriteFile(filepath.Join(dir, e.Name()), raw, 0o644)
	}
	os.WriteFile(filepath.Join(dir, "README.md"), []byte("# The library service\n\nHow to build it.\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "area-domain.md"), []byte("---\nkalka_kind: domain\nkalka_domain: area\nkalka_version: 1\n---\n# Area\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "area-plan.md"), []byte("---\nkalka_parent: any/area@v1\n---\n# On the area\n"), 0o644)
	os.WriteFile(filepath.Join(dir, "notices.md"), []byte("---\nkalka_parent: team-lending/library@v1\n---\n# Hold notices\n"), 0o644)
	return dir
}

var changing = regexp.MustCompile(`"((?:POST|PUT|PATCH|DELETE) /api/[^"]+)"`)

// changingRoutes are the API's routes other than GET, as the code of this
// package names them.
func changingRoutes(t *testing.T) []string {
	t.Helper()
	files, _ := filepath.Glob("*.go")
	var out []string
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range changing.FindAllStringSubmatch(string(raw), -1) {
			out = append(out, m[1])
		}
	}
	return out
}

// listing is every file and folder in dir, each file with its content.
func listing(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, _ error) error {
		rel, _ := filepath.Rel(dir, p)
		raw, _ := os.ReadFile(p)
		out = append(out, rel+"\n"+string(raw))
		return nil
	})
	return out
}

// A project folder is read, never written (spec 14.1): its page lists
// kalka's documents only, shows each to a reader, refuses every change
// with read-only, and leaves the folder as it was.
//
// kalka: kalka.projects#reads-only, kalka.projects#writes-refused, kalka.projects#no-identity, kalka.projects#kalka-documents-only
func TestProjectFolder(t *testing.T) {
	dir := projectFolder(t)
	before := listing(t, dir)
	p, err := NewProject(ProjectOptions{Dir: dir})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.ServeProject(ctx, ln); close(done) }()
	defer func() { cancel(); <-done }()
	base := "http://" + ln.Addr().String()
	call := func(method, path, body string, out any) int {
		req, _ := http.NewRequest(method, base+path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+p.Token())
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if out != nil {
			if err := json.Unmarshal(raw, out); err != nil {
				t.Fatalf("%s %s: %v %s", method, path, err, raw)
			}
		}
		return resp.StatusCode
	}

	var st core.Status
	if call("GET", "/api/status", "", &st); st.Project == nil || st.Project.Name != filepath.Base(p.ProjectInfo().Dir) || st.Email != "" {
		t.Fatalf("status %+v", st)
	}
	var list []store.Info
	call("GET", "/api/blueprints?team=personal", "", &list)
	var names []string
	for _, in := range list {
		names = append(names, filepath.Base(in.Path))
	}
	if got := strings.Join(names, " "); strings.Contains(got, "README") || !strings.Contains(got, "holds-on-return.md") || !strings.Contains(got, "notices.md") {
		t.Fatalf("list %s", got)
	}
	var doc core.DocView
	if code := call("GET", "/api/doc?path=holds-on-return.md", "", &doc); code != 200 || doc.Role != core.RoleReader || doc.Scope != core.ScopeProject || doc.Team != nil {
		t.Fatalf("doc %d %s %s", code, doc.Role, doc.Scope)
	}
	if doc.Plan == nil {
		t.Error("the plan graph is read in a project folder too")
	}
	// A domain document naming no team answers a pin of any team.
	var on core.DocView
	if call("GET", "/api/doc?path=area-plan.md", "", &on); len(on.DomainRefs) != 1 || !on.DomainRefs[0].Held {
		t.Errorf("a team-less domain is not found for the pin: %+v", on.DomainRefs)
	}
	var e api.Problem
	if code := call("POST", "/api/entries", `{"path":"holds-on-return.md","anchor":"","body":"x"}`, &e); code != http.StatusForbidden || e.Kind != core.KindReadOnly {
		t.Fatalf("comment: %d %+v", code, e)
	}
	if !strings.Contains(e.Error, "change its documents in the repository") {
		t.Errorf("the refusal does not say where to change it: %q", e.Error)
	}
	// So is every other request of the API that could change something.
	routes := changingRoutes(t)
	if len(routes) < 40 {
		t.Fatalf("only %d routes found", len(routes))
	}
	for _, r := range routes {
		method, path, _ := strings.Cut(r, " ")
		if path == openExternal {
			continue
		}
		var e api.Problem
		if code := call(method, path, "{}", &e); code != http.StatusForbidden || e.Kind != core.KindReadOnly {
			t.Errorf("%s: %d %+v", r, code, e)
		}
	}
	if code := call("POST", "/api/projects", `{"dir":"/"}`, &e); code != http.StatusForbidden {
		t.Fatalf("a project page opens no other: %d", code)
	}
	if after := listing(t, dir); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Fatalf("the folder changed:\n%v\n%v", before, after)
	}
	// With no configuration directory, nothing lands in the working
	// directory either.
	if _, err := os.Stat(core.ReadFile); err == nil {
		os.Remove(core.ReadFile)
		t.Fatal("read marks were written to the working directory")
	}
}

// The daemon serves a project opened from the app on its own port with
// its own token cookie, remembers it latest first, and forgets it on
// request (spec 14.1).
func TestDaemonOpensProjects(t *testing.T) {
	n := newWorld(t).node("ida@library.example")
	a, b := projectFolder(t), projectFolder(t)
	url, err := n.d.OpenProject(a)
	if err != nil || !strings.Contains(url, "?token="+n.d.Token()) || strings.Contains(url, n.d.APIAddr()) {
		t.Fatalf("%q %v", url, err)
	}
	if again, _ := n.d.OpenProject(a); again != url {
		t.Fatalf("a second open serves another page: %s %s", url, again)
	}
	n.d.OpenProject(b)
	ps := n.d.Projects()
	if len(ps) != 2 || filepath.Base(ps[0].Dir) != filepath.Base(b) {
		t.Fatalf("projects %+v", ps)
	}
	addr := strings.TrimSuffix(strings.TrimPrefix(url, "http://"), "/?token="+n.d.Token())
	req, _ := http.NewRequest("GET", "http://"+addr+"/api/status", nil)
	req.Header.Set("Authorization", "Bearer "+n.d.Token())
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var st core.Status
	json.NewDecoder(resp.Body).Decode(&st)
	resp.Body.Close()
	if st.Project == nil || st.Project.Home != "http://"+n.d.APIAddr()+"/" {
		t.Fatalf("status %+v", st.Project)
	}
	if err := n.d.ForgetProject(ps[0].Dir); err != nil || len(n.d.Projects()) != 1 {
		t.Fatalf("forget: %v %+v", err, n.d.Projects())
	}
	if _, err := n.d.OpenProject(filepath.Join(a, "holds-on-return.md")); err == nil {
		t.Fatal("a file is no project folder")
	}
}

// A browser sends a host's cookies to every port, so opening one page must
// not replace the sign-in of another: the main page, a project opened from
// it, and one served on its own by `kalka view`, whose token differs (the
// invariant own-cookie of design/blueprints/project-folders).
func TestPagesKeepTheirSignIn(t *testing.T) {
	n := newWorld(t).node("ida@library.example")
	opened, err := n.d.OpenProject(projectFolder(t))
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewProject(ProjectOptions{Dir: projectFolder(t)})
	if err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.ServeProject(ctx, ln); close(done) }()
	defer func() { cancel(); <-done }()

	jar, _ := cookiejar.New(nil) // like a browser's: one set for all ports
	browser := &http.Client{Jar: jar}
	pages := []struct{ name, url string }{
		{"the main page", n.d.URL()},
		{"a project opened from it", opened},
		{"a project on its own", "http://" + ln.Addr().String() + "/?token=" + p.Token()},
	}
	for i := range 2 * len(pages) { // each opened again after all the others
		pg := pages[i%len(pages)]
		resp, err := browser.Get(pg.url)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		for _, other := range pages[:min(i+1, len(pages))] {
			base, _, _ := strings.Cut(other.url, "?")
			resp, err := browser.Get(base + "api/status")
			if err != nil {
				t.Fatal(err)
			}
			resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("opening %s signed out %s: %d", pg.name, other.name, resp.StatusCode)
			}
		}
	}
}
