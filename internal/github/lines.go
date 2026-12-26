package github

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/golbinski/kalka/internal/ghref"
	"github.com/golbinski/kalka/internal/plugin"
	"github.com/golbinski/kalka/internal/refs"
	"github.com/golbinski/kalka/internal/resolve"
)

// Lines answers gh: references as a visitor, without the gh program: it is
// the one plugin (resolve.Plugins) of kalka's page in a browser. It reads
// each file once and asks nothing of the API, so it cannot tell what
// changed since base_sha, and it does not say.
type Lines struct {
	Client Client

	mu    sync.Mutex
	files map[string]*lineFile
}

type lineFile struct {
	done   chan struct{}
	answer Answer
	err    error
}

const scheme = "gh"

// Find has gh: only.
func (l *Lines) Find(s string) (string, error) {
	if s == scheme {
		return "GitHub", nil
	}
	return "", resolve.ErrNotHere
}

// ReadsItself says that no plugin is asked.
func (l *Lines) ReadsItself() {}

// Installed is the one scheme.
func (l *Lines) Installed() []string { return []string{scheme} }

// Capabilities are those of a plugin that only resolves.
func (l *Lines) Capabilities(_ context.Context, s string) (*plugin.Description, error) {
	if s != scheme {
		return nil, resolve.ErrNotHere
	}
	return &plugin.Description{Name: "GitHub", Schemes: []string{scheme}, Capabilities: plugin.Capabilities{Resolve: true}}, nil
}

func (l *Lines) IssueMeta(context.Context, string, []string) ([]plugin.IssueMeta, error) {
	return nil, resolve.ErrNotHere
}

func (l *Lines) Export(context.Context, string, plugin.ExportRequest) (*plugin.ExportResult, error) {
	return nil, resolve.ErrNotHere
}

func (l *Lines) Forget(string) {}

// Resolve reads the lines at the base_sha of the document's frontmatter.
func (l *Lines) Resolve(ctx context.Context, _ string, frontmatter map[string]any, in []refs.Ref) []refs.Result {
	return ghref.Resolve(frontmatter, in, func(src ghref.Source, in []refs.Ref) []refs.Result {
		if src.Host != "" && !strings.EqualFold(src.Host, "github.com") {
			return ghref.Fail(in, fmt.Sprintf("%s is on %s: %v", src.Repo, src.Host, resolve.ErrNotHere))
		}
		out := make([]refs.Result, len(in))
		limit := make(chan struct{}, atOnce)
		var wg sync.WaitGroup
		for i, r := range in {
			wg.Go(func() {
				limit <- struct{}{}
				defer func() { <-limit }()
				out[i] = l.one(ctx, src, r)
			})
		}
		wg.Wait()
		return out
	})
}

func (l *Lines) one(ctx context.Context, src ghref.Source, r refs.Ref) refs.Result {
	t, err := ghref.ParsePayload(r.Payload)
	if err != nil {
		return refs.Result{Ref: r.Ref, Error: err.Error()}
	}
	at, where := src.Base, "at "+src.Base[:min(7, len(src.Base))]
	if at == "" {
		at, where = "HEAD", "on the default branch"
	}
	a, err := l.file(ctx, src.Repo, at, t.Path)
	switch {
	case err != nil:
		return refs.Result{Ref: r.Ref, Error: "GitHub could not be reached"}
	case a.Status == 404:
		return refs.Result{Ref: r.Ref, Error: fmt.Sprintf("%s was not found in %s %s: the file or the commit does not exist, it is a folder, or the repository is private", t.Path, src.Repo, where)}
	case a.Status != 200:
		return refs.Result{Ref: r.Ref, Error: fmt.Sprintf("GitHub answered %d for %s", a.Status, t.Path)}
	}
	res := src.Show(r.Ref, t, at, a.Body)
	res.Status = where
	if src.Base == "" {
		res.Warnings = append([]refs.Warning{{Text: "the frontmatter has no base_sha: showing the default branch"}}, res.Warnings...)
	}
	return res
}

// file asks for a file once, however many references name it; one that got
// no lasting answer is asked for again the next time.
func (l *Lines) file(ctx context.Context, repo, at, p string) (Answer, error) {
	key := repo + "\n" + at + "\n" + p
	l.mu.Lock()
	f, ok := l.files[key]
	if !ok {
		f = &lineFile{done: make(chan struct{})}
		if l.files == nil {
			l.files = map[string]*lineFile{}
		}
		l.files[key] = f
	}
	l.mu.Unlock()
	if ok {
		select {
		case <-f.done:
			return f.answer, f.err
		case <-ctx.Done():
			return Answer{}, ctx.Err()
		}
	}
	f.answer, f.err = l.Client.File(ctx, repo, at, p)
	if f.err != nil || f.answer.Status != 200 && f.answer.Status != 404 {
		l.mu.Lock()
		delete(l.files, key)
		l.mu.Unlock()
	}
	close(f.done)
	return f.answer, f.err
}
