package daemon

// Project folders (spec 14.1): the page over a folder of documents kept
// with the code, read only. `kalka view` serves one on its own; the daemon
// serves those opened from the app, each on its own loopback port with the
// daemon's token, and remembers them in state.yaml.

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/resolve"
)

// ProjectOptions configure the page over a project folder.
type ProjectOptions struct {
	// Dir is the project folder.
	Dir string
	// ConfigDir, when set, is where plugin answers are cached; the folder
	// is never written.
	ConfigDir string
	// Plugins resolve trace references; nil means none.
	Plugins resolve.Plugins
	// Token is the API token; empty makes a random one.
	Token string
	// Home is the address of the kalka the project was opened from, for
	// the page's way back; empty for `kalka view`.
	Home string
	// Source, when set, is where the folder was read from.
	Source *core.ProjectSource
	// OpenExternal opens a link in the system browser.
	OpenExternal func(url string) error
	About        About
	Log          io.Writer
}

// ErrNoPlans: a folder that was read from elsewhere holds no document of
// kalka's.
var ErrNoPlans = errors.New("there are no plans in the folder")

// NewProject prepares the page over a project folder. It takes no lock:
// any number of project pages run beside a daemon.
func NewProject(o ProjectOptions) (*Daemon, error) {
	n, err := core.OpenProject(o.Dir, core.Options{ConfigDir: o.ConfigDir, Plugins: o.Plugins, Log: o.Log})
	if err != nil {
		return nil, err
	}
	n.SetProjectHome(o.Home)
	if o.Source != nil {
		if !n.HasDocuments() {
			return nil, ErrNoPlans
		}
		n.SetProjectSource(*o.Source)
	}
	token := o.Token
	if token == "" {
		tok := make([]byte, 32)
		_, _ = rand.Read(tok)
		token = hex.EncodeToString(tok)
	}
	opts := Options{OpenExternal: o.OpenExternal, About: o.About}
	opts.Options = core.Options{ConfigDir: o.ConfigDir, Plugins: o.Plugins}
	return &Daemon{Node: n, opts: opts, dir: o.ConfigDir, token: token}, nil
}

// ServeProject serves the project's page on ln until ctx ends.
func (d *Daemon) ServeProject(ctx context.Context, ln net.Listener) error {
	if d.apiAddr == "" { // OpenProject sets it before the page is served
		d.apiAddr = ln.Addr().String()
	}
	reqCtx, endRequests := context.WithCancel(context.Background())
	hs := &http.Server{Handler: d.Handler(), ReadHeaderTimeout: 10 * time.Second,
		BaseContext: func(net.Listener) context.Context { return reqCtx }}
	hs.RegisterOnShutdown(endRequests)
	go func() { _ = hs.Serve(ln) }()
	err := d.Node.RunProject(ctx)
	sctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if hs.Shutdown(sctx) != nil {
		_ = hs.Close()
	}
	return err
}

// projectRoutes are the requests of a project's page: the reads, and
// opening a link in the system browser, which changes nothing here.
func (d *Daemon) projectRoutes() *http.ServeMux {
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+openExternal, d.apiOpenExternal)
	mux.Handle("/api/", api.ReadOnly(api.Reads{Node: d.Node, About: d.opts.About}))
	return mux
}

const openExternal = "/api/open-external"

// ProjectView is a project folder as the switcher lists it.
type ProjectView struct {
	Dir  string `json:"dir"`
	Name string `json:"name"`
	// Missing: the folder is gone or is no folder any more.
	Missing bool `json:"missing,omitempty"`
}

// maxProjects is how many project folders the switcher remembers.
const maxProjects = 10

// Projects are the project folders opened from the app, the latest first.
func (d *Daemon) Projects() []ProjectView {
	d.set.mu.Lock()
	dirs := slices.Clone(d.set.st.Projects)
	d.set.mu.Unlock()
	out := []ProjectView{}
	for _, dir := range dirs {
		st, err := os.Stat(dir)
		out = append(out, ProjectView{Dir: dir, Name: filepath.Base(dir), Missing: err != nil || !st.IsDir()})
	}
	return out
}

// OpenProject serves the page over dir, or finds the one already served,
// and returns its address with the token. The folder moves to the top of
// the remembered list.
func (d *Daemon) OpenProject(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		abs = real
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		return "", fmt.Errorf("%s is not a folder", dir)
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.projects == nil {
		d.projects = map[string]*Daemon{}
	}
	p := d.projects[abs]
	if p == nil {
		if d.work == nil {
			return "", errors.New("kalka is not running")
		}
		p, err = NewProject(ProjectOptions{Dir: abs, ConfigDir: d.dir, Plugins: d.opts.Plugins, Token: d.token,
			Home: "http://" + d.apiAddr + "/", OpenExternal: d.opts.OpenExternal, About: d.opts.About, Log: d.opts.Log})
		if err != nil {
			return "", err
		}
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return "", err
		}
		p.apiAddr = ln.Addr().String()
		go func() { _ = p.ServeProject(d.work, ln) }()
		d.projects[abs] = p
	}
	d.rememberProject(abs)
	return p.URL(), nil
}

// ForgetProject drops dir from the remembered list.
func (d *Daemon) ForgetProject(dir string) error {
	d.set.mu.Lock()
	defer d.set.mu.Unlock()
	st := d.set.st
	st.Projects = slices.DeleteFunc(slices.Clone(st.Projects), func(p string) bool { return p == dir })
	if err := saveState(d.dir, st); err != nil {
		return err
	}
	d.set.st = st
	return nil
}

func (d *Daemon) rememberProject(dir string) {
	d.set.mu.Lock()
	defer d.set.mu.Unlock()
	st := d.set.st
	l := append([]string{dir}, slices.DeleteFunc(slices.Clone(st.Projects), func(p string) bool { return p == dir })...)
	if len(l) > maxProjects {
		l = l[:maxProjects]
	}
	st.Projects = l
	if saveState(d.dir, st) == nil {
		d.set.st = st
	}
}

func (d *Daemon) mountProjects(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, _ *http.Request) {
		api.WriteJSON(w, http.StatusOK, d.Projects())
	})
	mux.HandleFunc("POST /api/projects", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Dir    string `json:"dir"`
			Forget bool   `json:"forget,omitempty"`
		}
		if err := api.ReadBody(r, &req); err != nil || req.Dir == "" {
			api.Fail(w, http.StatusBadRequest, errors.New("name the folder: {\"dir\": …}"))
			return
		}
		if req.Forget {
			if err := d.ForgetProject(req.Dir); err != nil {
				api.Fail(w, http.StatusInternalServerError, err)
				return
			}
			api.WriteJSON(w, http.StatusOK, d.Projects())
			return
		}
		url, err := d.OpenProject(req.Dir)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, map[string]string{"url": url})
	})
}
