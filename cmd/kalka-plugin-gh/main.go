// kalka-plugin-gh resolves gh: references (spec 10.4) with the user's own
// `gh` CLI login; it keeps no token of its own.
//
//	gh:[<name>:]<path>[#L<a>[-L<b>]]
//
// Frontmatter keys it reads: repo (owner/name), base_sha, optional host
// (GitHub Enterprise), for references without a name; and repos, a map
// of names to the same three keys, for references to other repositories
// (spec 10.4). Results link to the file at the repository's base_sha and
// show the lines; a path changed on the default branch since base_sha
// gets a warning, found with one compare call per repository and batch.
//
// Everything taken from a blueprint is validated and passed to gh as API
// path or query parameters of a fixed endpoint, never through a shell.
package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"sync"

	"github.com/golbinski/kalka/internal/ghcli"
	"github.com/golbinski/kalka/internal/ghref"
	"github.com/golbinski/kalka/internal/refs"
)

// version is set at release build time with -ldflags "-X main.version=...".
var version = "dev"

const protocol = 2

type request struct {
	Protocol int    `json:"protocol"`
	Op       string `json:"op"`
	Context  struct {
		Frontmatter map[string]any `json:"frontmatter"`
	} `json:"context"`
	Refs  []refs.Ref `json:"refs"`
	Check bool       `json:"check"`
}

// api is GitHub as seen through `gh api`; tests replace it.
type api interface {
	// Get returns the HTTP status and body; accept "" means JSON.
	Get(endpoint, accept string) (int, []byte, error)
}

func main() {
	os.Exit(run(os.Stdin, os.Stdout, os.Stderr, func(host string) api { return ghcli.CLI{Host: host} }))
}

func run(stdin io.Reader, stdout, stderr io.Writer, newAPI func(host string) api) int {
	raw, err := io.ReadAll(io.LimitReader(stdin, 1<<20))
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var req request
	if err := json.Unmarshal(raw, &req); err != nil {
		fmt.Fprintln(stderr, "bad request:", err)
		return 1
	}
	enc := json.NewEncoder(stdout)
	switch req.Op {
	case "describe":
		// References only: gh: is not an issue tracker here (spec 10.3).
		_ = enc.Encode(map[string]any{"protocol": protocol, "name": "github", "version": version, "schemes": []string{"gh"},
			"capabilities": map[string]any{"resolve": true, "settings": map[string]any{}}})
		return 0
	case "settings":
		_ = enc.Encode(settingsAnswer(req.Check))
		return 0
	case "resolve":
		_ = enc.Encode(map[string]any{"protocol": protocol, "results": ghref.Resolve(req.Context.Frontmatter, req.Refs, func(src ghref.Source, in []refs.Ref) []refs.Result {
			return resolveRepo(src, in, newAPI(src.Host), stderr)
		})})
		return 0
	}
	fmt.Fprintln(stderr, "unknown op", req.Op)
	return 1
}

// resolveRepo resolves references to one repository; their payloads no
// longer carry its name.
func resolveRepo(src ghref.Source, in []refs.Ref, gh api, stderr io.Writer) []refs.Result {
	repo, base, host := src.Repo, src.Base, src.Host
	out := make([]refs.Result, len(in))
	failAll := func(msg string) []refs.Result { return ghref.Fail(in, msg) }
	web := "github.com"
	if host != "" {
		web = host
	}

	// Round 1, in parallel: the default branch (for staleness and as a
	// fallback) and whether the remote has base_sha.
	var info struct {
		DefaultBranch string `json:"default_branch"`
	}
	var commit struct {
		SHA string `json:"sha"`
	}
	var infoSt, commitSt int
	var infoBody, commitBody []byte
	var infoErr, commitErr error
	var round sync.WaitGroup
	round.Add(1)
	go func() {
		defer round.Done()
		infoSt, infoBody, infoErr = gh.Get("repos/"+repo, "")
	}()
	if base != "" {
		round.Add(1)
		go func() {
			defer round.Done()
			commitSt, commitBody, commitErr = gh.Get("repos/"+repo+"/commits/"+url.PathEscape(base), "")
		}()
	}
	round.Wait()
	switch {
	case infoErr != nil:
		return failAll(infoErr.Error())
	case infoSt == 404:
		return failAll(fmt.Sprintf("repository %s not found on %s, or your gh login cannot see it", repo, web))
	case infoSt != 200 || json.Unmarshal(infoBody, &info) != nil || info.DefaultBranch == "":
		return failAll(fmt.Sprintf("GitHub answered %d for repository %s", infoSt, repo))
	}
	branch := info.DefaultBranch

	// Where to read: base_sha if the remote has it, else the default branch
	// with a warning on every result.
	at, short := branch, ""
	var common []refs.Warning
	switch {
	case base == "":
		common = append(common, refs.Warning{Text: "the frontmatter has no base_sha: showing " + branch})
	case commitErr == nil && commitSt == 200 && json.Unmarshal(commitBody, &commit) == nil && len(commit.SHA) >= 7:
		at, short = commit.SHA, commit.SHA[:7]
	default:
		common = append(common, refs.Warning{Text: fmt.Sprintf("base_sha %s is not on %s (an unpushed commit?): showing %s", base, web, branch)})
	}

	// Round 2, in parallel: one compare call for the batch (staleness) and
	// the files.
	changed := map[string]bool{}
	truncated, ahead, compared := false, 0, false
	var cmpDone sync.WaitGroup
	if short != "" {
		cmpDone.Add(1)
		go func() {
			defer cmpDone.Done()
			var cmp struct {
				AheadBy int `json:"ahead_by"`
				Files   []struct {
					Filename         string `json:"filename"`
					PreviousFilename string `json:"previous_filename"`
				} `json:"files"`
			}
			st, body, err := gh.Get("repos/"+repo+"/compare/"+url.PathEscape(at)+"..."+url.PathEscape(branch), "")
			if err != nil || st != 200 || json.Unmarshal(body, &cmp) != nil {
				fmt.Fprintf(stderr, "compare %s %s...%s: status %d %v\n", repo, short, branch, st, err)
				return
			}
			compared, ahead, truncated = true, cmp.AheadBy, len(cmp.Files) >= 300
			for _, f := range cmp.Files {
				changed[f.Filename] = true
				if f.PreviousFilename != "" {
					changed[f.PreviousFilename] = true
				}
			}
		}()
	}

	// File contents, once per path, a few at a time.
	type file struct {
		status int
		body   []byte
		dir    bool
		err    error
	}
	files := map[string]*file{}
	var mu sync.Mutex
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	targets := make([]ghref.Target, len(in))
	errs := make([]error, len(in))
	for i, r := range in {
		targets[i], errs[i] = ghref.ParsePayload(r.Payload)
		if errs[i] != nil {
			continue
		}
		p := targets[i].Path
		mu.Lock()
		if _, ok := files[p]; ok {
			mu.Unlock()
			continue
		}
		f := &file{}
		files[p] = f
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			f.status, f.body, f.err = gh.Get("repos/"+repo+"/contents/"+ghref.EscapePath(p)+"?ref="+url.QueryEscape(at), "application/vnd.github.raw")
			// A directory answers with a JSON listing even when raw is asked.
			f.dir = f.status == 200 && bytes.HasPrefix(bytes.TrimSpace(f.body), []byte("[{"))
		}()
	}
	wg.Wait()
	cmpDone.Wait()

	where := branch
	if short != "" {
		where = short
	}
	for i, r := range in {
		res := refs.Result{Ref: r.Ref}
		t := targets[i]
		f := files[t.Path]
		switch {
		case errs[i] != nil:
			res.Error = errs[i].Error()
		case f.err != nil:
			res.Error = f.err.Error()
		case f.status == 404:
			res.Error = fmt.Sprintf("%s does not exist in %s at %s", t.Path, repo, where)
		case f.status != 200:
			res.Error = fmt.Sprintf("GitHub answered %d for %s", f.status, t.Path)
		default:
			if f.dir {
				res = src.ShowFolder(r.Ref, t, at)
			} else {
				res = src.Show(r.Ref, t, at, f.body)
			}
			res.Warnings = append(append([]refs.Warning{}, common...), res.Warnings...)
			switch {
			case !compared:
			case changed[t.Path]:
				res.Warnings = append(res.Warnings, refs.Warning{Text: fmt.Sprintf("changed on %s since %s (%s is %d commits ahead)", branch, short, branch, ahead)})
			case truncated:
				res.Warnings = append(res.Warnings, refs.Warning{Text: fmt.Sprintf("could not tell whether this changed: more than 300 files differ between %s and %s", short, branch)})
			default:
				res.Status = fmt.Sprintf("unchanged on %s since %s", branch, short)
			}
			if short != "" && res.Status == "" {
				res.Status = "at " + short
			} else if short == "" {
				res.Status = "on " + branch
			}
		}
		out[i] = res
	}
	return out
}

// authProbe asks gh whether it is logged in; tests replace it.
var authProbe = ghcli.Login

// settingsAnswer is the plugin's state: it has nothing to set, because it
// uses gh's own login (spec 10.6).
func settingsAnswer(check bool) map[string]any {
	type status struct {
		State   string `json:"state"`
		Message string `json:"message"`
		Detail  string `json:"detail,omitempty"`
		Checked bool   `json:"checked"`
	}
	var s status
	hint := map[string]any{"text": "This plugin uses the GitHub CLI's login; log in with gh.", "command": "gh auth login", "url": "https://cli.github.com"}
	switch authProbe(check) {
	case ghcli.LoggedIn:
		s = status{State: "ready", Message: "Uses the GitHub CLI's login to github.com.", Detail: "Other GitHub hosts use gh's login to them."}
	case ghcli.LoggedOut:
		s = status{State: "needs-setup", Message: "The GitHub CLI is not logged in to github.com."}
		if check {
			s = status{State: "error", Message: "GitHub did not accept the GitHub CLI's login to github.com."}
		}
	default:
		s = status{State: "needs-setup", Message: "The GitHub CLI (gh) is not installed."}
		hint = map[string]any{"text": "Install the GitHub CLI, then log in with gh.", "command": "gh auth login", "url": "https://cli.github.com"}
	}
	s.Checked = check
	return map[string]any{"protocol": protocol, "status": s, "fields": []any{}, "hint": hint}
}
