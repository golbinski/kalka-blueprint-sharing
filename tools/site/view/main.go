//go:build js && wasm

// Command view is kalka view in a browser: the program of the site's page
// that shows a folder of a repository on GitHub, read only (spec 14.1).
// There is no server. It reads the folder into the page's memory, opens it
// as `kalka view` opens a folder, and answers the page's requests with the
// same handler. web/page/kalka.ts is the other side.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"syscall/js"
	"time"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/github"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	v := &viewer{ctx: context.Background()}
	js.Global().Get("kalkaReady").Invoke(js.ValueOf(map[string]any{
		"locate": promised(v.locate),
		"open":   promised(v.open),
		"call":   promised(v.call),
		"events": js.FuncOf(v.events),
	}))
	select {}
}

// visitor asks GitHub with the browser's fetch.
var visitor = github.Visitor{Fetch: fetch}

// patience is how long a folder may take. Then the page says that GitHub
// could not be reached, rather than that it is still reading.
const patience = time.Minute

type viewer struct {
	ctx  context.Context
	node *core.Node
	api  http.Handler
}

type object = map[string]any

// locate turns an address on GitHub into the page's own.
func (v *viewer) locate(a []js.Value) (object, error) {
	at, err := github.ParseURL(a[0].String())
	if err != nil {
		return nil, err
	}
	return object{"query": at.Query()}, nil
}

// open reads the folder the page's address names. It answers with the file
// the address names, or with what went wrong and a link to look at.
func (v *viewer) open(a []js.Value) (object, error) {
	q, err := url.ParseQuery(strings.TrimPrefix(a[0].String(), "?"))
	if err != nil {
		return nil, errors.New("the address of this page cannot be read")
	}
	at, err := github.FromQuery(q)
	if err != nil {
		return nil, err
	}
	failed := func(err error) (object, error) {
		var e *github.Error
		if !errors.As(err, &e) {
			return nil, err
		}
		return object{"error": e.Page(), "kind": e.Kind, "link": at.URL()}, nil
	}
	dir := filepath.Join("/", github.FolderName(at))
	ctx, cancel := context.WithTimeout(v.ctx, patience)
	defer cancel()
	f, err := github.Read(ctx, visitor, at, dir)
	if err != nil {
		return failed(err)
	}
	n, err := core.OpenProject(dir, core.Options{Plugins: &github.Lines{Client: visitor}})
	if err != nil {
		return nil, err
	}
	if f.File == "" && !n.HasDocuments() {
		return failed(f.Empty())
	}
	n.SetProjectSource(f.Source())
	v.node = n
	v.api = api.ReadOnly(api.Reads{Node: n, About: api.About{Version: version}})
	go func() { _ = n.RunProject(v.ctx) }()
	return object{"file": f.File}, nil
}

// answer is a response kept in memory.
type answer struct {
	head http.Header
	code int
	body bytes.Buffer
}

func (w *answer) Header() http.Header         { return w.head }
func (w *answer) WriteHeader(code int)        { w.code = code }
func (w *answer) Write(b []byte) (int, error) { return w.body.Write(b) }

// call answers one request of the page: method, path and body.
func (v *viewer) call(a []js.Value) (object, error) {
	if v.api == nil {
		return nil, errors.New("no folder is open")
	}
	r, err := http.NewRequestWithContext(v.ctx, a[0].String(), a[1].String(), strings.NewReader(a[2].String()))
	if err != nil {
		return nil, err
	}
	w := &answer{head: http.Header{}, code: http.StatusOK}
	v.api.ServeHTTP(w, r)
	return object{"status": w.code, "text": w.body.String()}, nil
}

// events hands the live updates to a function of the page: their type and
// their data as JSON.
func (v *viewer) events(_ js.Value, a []js.Value) any {
	on := a[0]
	if v.node == nil {
		return nil
	}
	ch, _ := v.node.Bus().Subscribe()
	go func() {
		for e := range ch {
			data, err := json.Marshal(e.Data)
			if err == nil {
				on.Invoke(e.Type, string(data))
			}
		}
	}()
	return nil
}

// promised makes a function of the page that answers with a Promise. The
// work runs beside the page's event loop, which a request needs to finish.
func promised(f func([]js.Value) (object, error)) js.Func {
	return js.FuncOf(func(_ js.Value, args []js.Value) any {
		var run js.Func
		run = js.FuncOf(func(_ js.Value, p []js.Value) any {
			yes, no := p[0], p[1]
			go func() {
				defer run.Release()
				v, err := f(args)
				if err != nil {
					no.Invoke(js.Global().Get("Error").New(err.Error()))
					return
				}
				yes.Invoke(js.ValueOf(v))
			}()
			return nil
		})
		return js.Global().Get("Promise").New(run)
	})
}
