package cli

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/golbinski/kalka/internal/github"
)

// kalka view with an address reads the folder from GitHub, says what it
// serves and at which commit, and serves it as any project folder.
func TestViewAddress(t *testing.T) {
	const commit = "17a843618cce9d6d6e741f6d093c511b10a90641"
	hub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch p := r.URL.Path; {
		case p == "/repos/org/svc/commits/main":
			fmt.Fprint(w, commit)
		case p == "/repos/org/svc/git/trees/"+commit+":docs/plans":
			fmt.Fprint(w, `{"tree":[{"path":"hold.md","mode":"100644","type":"blob","size":60},{"path":"big.md","mode":"100644","type":"blob","size":9000000}]}`)
		case p == "/repos/org/svc/git/trees/"+commit+":notes":
			fmt.Fprint(w, `{"tree":[{"path":"README.md","mode":"100644","type":"blob","size":9}]}`)
		case p == "/org/svc/"+commit+"/docs/plans/hold.md":
			fmt.Fprint(w, "# Hold a book\n\n```goals\ngoal G1: A book is held\n```\n")
		case p == "/org/svc/"+commit+"/notes/README.md":
			fmt.Fprint(w, "# Notes\n")
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer hub.Close()
	old := viewer
	defer func() { viewer = old }()
	viewer = func() (github.Client, bool) {
		return github.Visitor{Fetch: github.HTTP, APIBase: hub.URL, RawBase: hub.URL}, false
	}

	for address, want := range map[string]string{
		"https://github.com/org/none":                "view: org/none does not exist, or it is private: to read a private repository, sign in with gh auth login",
		"https://github.com/org/svc/tree/main/notes": "view: there are no plans of kalka in org/svc, notes at 17a8436",
		"https://github.com/org/svc/tree/main/nope":  "view: nope in org/svc does not exist",
		"https://github.com/org/svc/issues/4":        "view: ",
	} {
		var out, errs bytes.Buffer
		if code := cmdView([]string{address, "--print"}, &out, &errs); code != exitProblems || !strings.HasPrefix(errs.String(), want) || out.Len() > 0 {
			t.Errorf("%s: %d %q %q", address, code, out.String(), errs.String())
		}
	}

	ctx, stop := context.WithCancel(context.Background())
	outR, outW := io.Pipe()
	var errs bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- viewAddress(ctx, "https://github.com/org/svc/blob/main/docs/plans/hold.md", t.TempDir(), 0, true, outW, &errs)
	}()
	page, err := bufio.NewReader(outR).ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	page = strings.TrimSpace(page)
	if !strings.HasSuffix(page, "#/doc/hold.md") {
		t.Errorf("the page is %s", page)
	}
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar}
	if r, err := c.Get(page); err != nil {
		t.Fatal(err)
	} else {
		r.Body.Close()
	}
	r, err := c.Get(page[:strings.Index(page, "/?")] + "/api/status")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(r.Body)
	r.Body.Close()
	for _, want := range []string{`"repo":"org/svc"`, `"path":"docs/plans"`, `"commit":"` + commit + `"`, `"name":"plans"`, `"left":["big.md: `} {
		if !strings.Contains(string(body), want) {
			t.Errorf("no %s in %s", want, body)
		}
	}
	stop()
	if code := <-done; code != exitOK {
		t.Errorf("ended with %d", code)
	}
	said := errs.String()
	if !strings.Contains(said, "kalka: serving org/svc, docs/plans at 17a8436, read only; stop with Ctrl-C\n") || !strings.Contains(said, "left out big.md") {
		t.Errorf("said %q", said)
	}
}
