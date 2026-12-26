package daemon

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/doctor"
	"github.com/golbinski/kalka/internal/fsutil"
	"github.com/golbinski/kalka/samples"
)

// DaemonFile tells the CLI where the API is and holds its token (spec 13).
const DaemonFile = "daemon.json"

// CookieName starts the name of the cookie that holds the token in a
// browser.
const CookieName = "kalka_token"

// CookieFor is the token cookie of the listener on port: a browser sends a
// cookie to every port of a host, so each listener (the daemon, a project
// folder) keeps its own.
func CookieFor(port string) string { return CookieName + "_" + port }

// Endpoint is the content of daemon.json.
type Endpoint struct {
	Addr  string `json:"addr"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

func (d *Daemon) writeDaemonFile() error {
	data, _ := json.Marshal(Endpoint{Addr: d.apiAddr, Token: d.token, PID: os.Getpid()})
	return fsutil.WritePrivate(filepath.Join(d.dir, DaemonFile), data)
}

func (d *Daemon) removeDaemonFile() {
	p := filepath.Join(d.dir, DaemonFile)
	if raw, err := os.ReadFile(p); err == nil {
		var e Endpoint
		if json.Unmarshal(raw, &e) == nil && e.Token == d.token {
			_ = os.Remove(p)
		}
	}
}

// Handler is the local API with its guards.
func (d *Daemon) Handler() http.Handler {
	routes := d.routes
	if d.ProjectInfo() != nil {
		routes = d.projectRoutes
	}
	return gate{token: d.token, port: d.port, noUI: d.opts.NoUI}.wrap(routes())
}

func (d *Daemon) routes() *http.ServeMux {
	mux := http.NewServeMux()
	api.Reads{Node: d.Node, About: d.opts.About, Opened: func(path string) { _, _ = d.MarkSeen(path) }}.Mount(mux)
	mux.HandleFunc("POST /api/entries", d.apiEntry)
	mux.HandleFunc("POST /api/waiting/seen", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		had, err := d.MarkSeen(q.Path)
		if err != nil {
			api.Fail(w, http.StatusInternalServerError, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, map[string]bool{"cleared": had})
	})
	mux.HandleFunc("POST /api/read", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		if err := d.MarkRead(q.Path); err != nil {
			api.Fail(w, http.StatusInternalServerError, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, map[string]bool{"read": true})
	})
	mux.HandleFunc("POST /api/seeds", d.apiBud)
	mux.HandleFunc("POST /api/backlink", d.apiBacklink)
	mux.HandleFunc("POST /api/promote", d.apiPromote)
	d.mountTeams(mux)
	d.mountJoins(mux)
	d.mountTransfers(mux)
	d.mountReleases(mux)
	d.mountMeta(mux)
	d.mountAdoption(mux)
	d.mountDomains(mux)
	mux.HandleFunc("POST /api/shutdown", func(w http.ResponseWriter, _ *http.Request) {
		api.WriteJSON(w, http.StatusOK, map[string]int{"pid": os.Getpid()})
		// Send the answer before the server starts closing, or the caller
		// can see a dropped connection and take kalka for not running.
		if f, ok := w.(http.Flusher); ok {
			f.Flush()
		}
		go d.Shutdown()
	})
	mux.HandleFunc("POST /api/open-external", d.apiOpenExternal)
	mux.HandleFunc("POST /api/pick-folder", apiPickFolder)
	mux.HandleFunc("POST /api/open-folder", d.apiOpenFolder)
	mux.HandleFunc("POST /api/ui/show", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path  string `json:"path"`
			Route string `json:"route"`
		}
		_ = api.ReadBody(r, &q)
		if q.Route != "" && !ValidRoute(q.Route) {
			api.Fail(w, http.StatusBadRequest, errors.New("a route is #/ and a path of the page"))
			return
		}
		if d.Bus().Shells() == 0 {
			api.WriteJSON(w, http.StatusConflict, api.Problem{Error: "no desktop window is attached", Kind: core.KindNoShell})
			return
		}
		ev := map[string]string{"path": q.Path}
		if q.Route != "" {
			ev = map[string]string{"route": q.Route}
		}
		d.Bus().Publish(core.BusEvent{Type: "ui-show", Data: ev})
		api.WriteJSON(w, http.StatusOK, map[string]bool{"shown": true})
	})
	// kalka samples (spec 12.1): the sample blueprints into Personal.
	mux.HandleFunc("POST /api/samples", func(w http.ResponseWriter, r *http.Request) {
		written, err := samples.Seed(d.opts.Config.Folder)
		if err != nil {
			api.Fail(w, http.StatusInternalServerError, err)
			return
		}
		if written == nil {
			written = []string{}
		}
		api.WriteJSON(w, http.StatusOK, map[string]any{"written": written})
	})
	// kalka doctor's checks, run by the daemon (spec 12.5): it answers, so
	// the daemon and its API are ok.
	mux.HandleFunc("GET /api/doctor", func(w http.ResponseWriter, r *http.Request) {
		p := d.doctorProbes()
		p.Daemon = func(context.Context) doctor.DaemonState { return doctor.DaemonState{Running: true} }
		api.WriteJSON(w, http.StatusOK, doctor.Run(r.Context(), p))
	})
	d.mountAgents(mux)
	mux.HandleFunc("GET /api/summary", func(w http.ResponseWriter, _ *http.Request) { api.WriteJSON(w, http.StatusOK, d.Summary()) })
	mux.HandleFunc("GET /api/settings", d.apiSettings)
	mux.HandleFunc("PUT /api/settings", d.apiSettings)
	mux.HandleFunc("POST /api/rendezvous", d.apiRendezvous)
	d.mountUpdates(mux)
	d.mountPlugins(mux)
	mux.HandleFunc("POST /api/pause", d.apiPause(true))
	mux.HandleFunc("POST /api/resume", d.apiPause(false))
	d.mountProjects(mux)
	return mux
}

func (d *Daemon) port() string {
	_, p, _ := net.SplitHostPort(d.apiAddr)
	return p
}

func jsonMarshal(v any) ([]byte, error) { return json.Marshal(v) }

func (d *Daemon) apiEntry(w http.ResponseWriter, r *http.Request) {
	var req core.EntryRequest
	if err := api.ReadBody(r, &req); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	e, err := d.AddEntry(req)
	if err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]string{"id": e.ID, "anchor": e.Anchor, "kind": e.Kind})
}

func (d *Daemon) apiBud(w http.ResponseWriter, r *http.Request) {
	var req core.BudRequest
	if err := api.ReadBody(r, &req); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	res, err := d.Bud(req)
	if err != nil && res.Seed == "" {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	// A seed written without its backlink is still a success: the UI
	// offers "add the backlink" from res.BacklinkError.
	api.WriteJSON(w, http.StatusOK, res)
}

func (d *Daemon) apiBacklink(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Seed   string `json:"seed"`
		Parent string `json:"parent"`
		From   string `json:"from,omitempty"`
	}
	if err := api.ReadBody(r, &req); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	e, err := d.Backlink(req.Seed, req.Parent, req.From)
	if err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	id := ""
	if e != nil {
		id = e.ID
	}
	api.WriteJSON(w, http.StatusOK, map[string]string{"entry": id})
}

func (d *Daemon) apiPromote(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Path string `json:"path"`
	}
	if err := api.ReadBody(r, &req); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	if err := d.Promote(req.Path); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ExternalURL checks a link the page asks to open outside (spec 13): an
// absolute http or https URL with a host, nothing else (no file:, no
// javascript:, no custom schemes that start other programs).
func ExternalURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return "", errors.New("only http and https links open outside kalka")
	}
	return u.String(), nil
}

// apiOpenExternal opens a link in the system browser, for a page shown in
// the desktop window, which has no tabs.
func (d *Daemon) apiOpenExternal(w http.ResponseWriter, r *http.Request) {
	var q struct {
		URL string `json:"url"`
	}
	if err := api.ReadBody(r, &q); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	u, err := ExternalURL(q.URL)
	if err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	if d.opts.OpenExternal == nil {
		api.Fail(w, http.StatusNotImplemented, errors.New("this kalka cannot open a browser"))
		return
	}
	if err := d.opts.OpenExternal(u); err != nil {
		api.Fail(w, http.StatusInternalServerError, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]bool{"opened": true})
}

// apiOpenFolder shows the blueprint folder, or a folder in it, in the
// file manager: Settings' and Personal's "Open folder".
func (d *Daemon) apiOpenFolder(w http.ResponseWriter, r *http.Request) {
	var q struct {
		Path string `json:"path"`
	}
	if err := api.ReadBody(r, &q); err != nil {
		api.Fail(w, http.StatusBadRequest, err)
		return
	}
	root := d.Folder()
	dir := filepath.Join(root, filepath.FromSlash(q.Path))
	if rel, err := filepath.Rel(root, dir); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		api.Fail(w, http.StatusBadRequest, errors.New("only folders inside the blueprint folder can be opened"))
		return
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		api.Fail(w, http.StatusNotFound, fmt.Errorf("no folder %s", dir))
		return
	}
	if d.opts.OpenFolder == nil {
		api.Fail(w, http.StatusNotImplemented, fmt.Errorf("this kalka cannot open a file manager; the folder is %s", dir))
		return
	}
	if err := d.opts.OpenFolder(dir); err != nil {
		api.Fail(w, http.StatusInternalServerError, err)
		return
	}
	api.WriteJSON(w, http.StatusOK, map[string]string{"opened": dir})
}
