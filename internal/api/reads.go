package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/rules"
)

// About is what `kalka version` prints, for the page.
type About struct {
	Version        string `json:"version"`
	WireProtocol   int    `json:"wire_protocol"`
	PluginProtocol int    `json:"plugin_protocol"`
}

// Reads answers the requests that change nothing.
type Reads struct {
	Node  *core.Node
	About About
	// Opened, if set, is told the path of each document that is opened
	// (spec 11.3: opening clears its handed-to-you item).
	Opened func(path string)
}

// Mount adds the requests to mux, and the answer to an unknown one.
func (a Reads) Mount(mux *http.ServeMux) {
	n := a.Node
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, http.StatusOK, n.State()) })
	mux.HandleFunc("GET /api/about", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, http.StatusOK, a.About) })
	mux.HandleFunc("GET /api/blueprints", List(n, func(sc core.Scope) any { return n.BlueprintsIn(sc) }))
	mux.HandleFunc("GET /api/seeds", List(n, func(sc core.Scope) any { return n.SeedsIn(sc) }))
	mux.HandleFunc("GET /api/domains", List(n, func(sc core.Scope) any { return n.DomainsIn(sc) }))
	// The issues the blueprints name (spec 10.5).
	mux.HandleFunc("GET /api/issues", List(n, func(sc core.Scope) any { return n.IssuesIn(sc) }))
	mux.HandleFunc("GET /api/waiting", Get(http.StatusBadRequest, func(r *http.Request) (any, error) { return n.Waiting(r.URL.Query().Get("team")) }))
	mux.HandleFunc("GET /api/unread", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, http.StatusOK, n.Unread()) })
	mux.HandleFunc("GET /api/doc", a.doc)
	mux.HandleFunc("GET /api/context", a.context)
	mux.HandleFunc("GET /api/what-if", a.whatIf)
	mux.HandleFunc("GET /api/graph", a.graph)
	// The rule registry (spec 6.17): the app shows a rule's name and
	// meaning beside its diagnostics.
	mux.HandleFunc("GET /api/rules", func(w http.ResponseWriter, _ *http.Request) { WriteJSON(w, http.StatusOK, rules.All()) })
	// What releasing a domain document's current text would mean for the
	// held blueprints referencing it (spec 11.1).
	mux.HandleFunc("GET /api/domain-impact", Get(http.StatusNotFound, func(r *http.Request) (any, error) { return n.DomainImpact(r.URL.Query().Get("path")) }))
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) { events(n.Bus(), w, r) })
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		Fail(w, http.StatusNotFound, errors.New("no such API endpoint"))
	})
}

// ReadOnly is the whole API of a project folder (spec 14.1): the reads,
// and a refusal of every request that would change something.
func ReadOnly(a Reads) http.Handler {
	mux := http.NewServeMux()
	a.Mount(mux)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			Fail(w, http.StatusForbidden, core.ErrReadOnly)
			return
		}
		mux.ServeHTTP(w, r)
	})
}

func (a Reads) doc(w http.ResponseWriter, r *http.Request) {
	var ver int64
	if s := r.URL.Query().Get("v"); s != "" {
		if _, err := fmt.Sscanf(s, "%d", &ver); err != nil {
			Fail(w, http.StatusBadRequest, errors.New("v must be a version number"))
			return
		}
	}
	v, err := a.Node.DocumentAt(r.Context(), r.URL.Query().Get("path"), ver)
	if err != nil {
		Fail(w, http.StatusNotFound, err)
		return
	}
	if ver == 0 && a.Opened != nil {
		a.Opened(v.Path)
	}
	WriteJSON(w, http.StatusOK, v)
}

// context is the agent context of a document (spec 6.18), the same as
// kalka context prints; ?full=1 as kalka context --full.
func (a Reads) context(w http.ResponseWriter, r *http.Request) {
	c, err := a.Node.AgentContext(r.URL.Query().Get("path"), r.URL.Query().Get("full") == "1")
	if err != nil {
		Fail(w, http.StatusBadRequest, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"context": c, "markdown": c.Markdown()})
}

// whatIf is what kalka what-if prints of a document (docs/what-if.md).
func (a Reads) whatIf(w http.ResponseWriter, r *http.Request) {
	l, err := a.Node.WhatIf(r.URL.Query().Get("path"))
	if err != nil {
		Fail(w, http.StatusBadRequest, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"list": l, "markdown": l.Markdown()})
}

// graph is the graph canvas around a document (spec 6.18, 11.1), the
// same lens kalka graph prints: ?path=, or ?team= and ?id= (the route
// names documents by kalka_id). rel says where the focus is held.
func (a Reads) graph(w http.ResponseWriter, r *http.Request) {
	path := r.URL.Query().Get("path")
	if id := r.URL.Query().Get("id"); id != "" {
		sc, err := a.Node.ResolveScope(r.URL.Query().Get("team"))
		if err != nil {
			Fail(w, http.StatusBadRequest, err)
			return
		}
		rel, err := a.Node.Locate(sc, id)
		if err != nil {
			Fail(w, http.StatusNotFound, err)
			return
		}
		path = rel
	}
	g, rel, err := a.Node.Graph(path)
	if err != nil {
		Fail(w, http.StatusBadRequest, err)
		return
	}
	// The tracker status of the cards is the reader's, beside the graph,
	// never in it (spec 10.5, 11.1).
	WriteJSON(w, http.StatusOK, map[string]any{"graph": g, "rel": rel, "issues": a.Node.GraphIssues(g)})
}

// events streams bus events as server-sent events. A page counts as
// a connected UI; a desktop shell's control stream (?shell=1) counts as an
// attached shell instead, which then presents notices.
func events(b *core.Bus, w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	subscribe := b.Subscribe
	if r.URL.Query().Get("shell") == "1" {
		subscribe = b.SubscribeShell
	}
	ch, cancel := subscribe()
	defer cancel()
	_, _ = w.Write([]byte(": hello\n\n"))
	fl.Flush()
	t := time.NewTicker(25 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-t.C:
			_, _ = w.Write([]byte(": ping\n\n"))
		case e := <-ch:
			data, err := json.Marshal(e.Data)
			if err != nil {
				continue
			}
			_, _ = w.Write([]byte("event: " + e.Type + "\ndata: " + string(data) + "\n\n"))
		}
		fl.Flush()
	}
}
