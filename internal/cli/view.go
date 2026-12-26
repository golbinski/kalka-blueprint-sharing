package cli

// kalka view (spec 14.1): the page over a project folder, read only.

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/golbinski/kalka/internal/config"
	"github.com/golbinski/kalka/internal/daemon"
	"github.com/golbinski/kalka/internal/ghcli"
	"github.com/golbinski/kalka/internal/github"
	"github.com/golbinski/kalka/internal/name"
	"github.com/golbinski/kalka/internal/plugin"
	"github.com/golbinski/kalka/internal/resolve"
)

func cmdView(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("view", flag.ContinueOnError)
	fs.SetOutput(stderr)
	print := fs.Bool("print", false, "print the address instead of opening a browser")
	alone := fs.Bool("standalone", false, "serve the page from this process even when kalka runs")
	port := fs.Int("port", 0, "the loopback port to serve on (default: any free one)")
	rest, err := parseInterspersed(fs, args)
	if err != nil || len(rest) > 1 {
		fmt.Fprintf(stderr, "usage: %s view [<folder>|<address on GitHub>] [--print] [--standalone] [--port <n>]\n", name.Binary)
		return exitUsage
	}
	dir := "."
	if len(rest) == 1 {
		dir = rest[0]
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	// A folder of that name on this machine goes first.
	if _, err := os.Stat(dir); err != nil && github.IsAddress(dir) {
		tmp, err := os.MkdirTemp("", "kalka-view-")
		if err != nil {
			fmt.Fprintln(stderr, "view:", err)
			return exitProblems
		}
		defer os.RemoveAll(tmp)
		return viewAddress(ctx, dir, tmp, *port, *print, stdout, stderr)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return exitProblems
	}
	if st, err := os.Stat(abs); err != nil || !st.IsDir() {
		fmt.Fprintf(stderr, "view: %s is not a folder\n", dir)
		return exitProblems
	}
	// A running kalka serves it, so the app lists it among the projects.
	cfgDir, _ := config.Dir()
	if !*alone && *port == 0 && cfgDir != "" {
		ctx, cancel := context.WithTimeout(ctx, startTimeout)
		defer cancel()
		if c := answering(ctx, cfgDir); c != nil {
			url, err := c.OpenProject(ctx, abs)
			if err != nil {
				fmt.Fprintln(stderr, "view:", err)
				return exitProblems
			}
			return showPage(url, *print, stdout)
		}
	}
	return serveProject(ctx, daemon.ProjectOptions{Dir: abs, Plugins: installed(cfgDir)}, abs, "", *port, *print, stdout, stderr)
}

// viewer reads from GitHub: with the login of the gh program when there is
// one, so that private repositories work, else as a visitor.
var viewer = func() (c github.Client, signedIn bool) {
	if ghcli.Login(true) == ghcli.LoggedIn {
		return github.Login{}, true
	}
	return github.Visitor{Fetch: github.HTTP}, false
}

// viewAddress serves a folder of a repository, read into tmp. It is not
// kept, and the app does not learn of it.
func viewAddress(ctx context.Context, address, tmp string, port int, print bool, stdout, stderr io.Writer) int {
	failed := func(err error) int {
		if ctx.Err() == nil {
			fmt.Fprintln(stderr, "view:", err)
		}
		return exitProblems
	}
	at, err := github.ParseURL(address)
	if err != nil {
		return failed(err)
	}
	client, signedIn := viewer()
	dir := filepath.Join(tmp, github.FolderName(at))
	f, err := github.Read(ctx, client, at, dir)
	if err != nil {
		return failed(err)
	}
	src := f.Source()
	o := daemon.ProjectOptions{Dir: dir, Source: &src, Plugins: &github.Lines{Client: client}}
	if signedIn {
		cfgDir, _ := config.Dir()
		if p := installed(cfgDir); p != nil {
			o.Plugins = p
		}
	}
	what, page := src.Repo, ""
	if src.Path != "" {
		what += ", " + src.Path
	}
	if f.File != "" {
		page = "#/doc/" + url.PathEscape(f.File)
	}
	for _, l := range f.Left {
		fmt.Fprintln(stderr, "view: left out", l)
	}
	if f.Truncated {
		fmt.Fprintln(stderr, "view: GitHub did not list all files of this folder; some plans may be missing")
	}
	return serveProject(ctx, o, what+" at "+src.Commit[:7], page, port, print, stdout, stderr)
}

// installed are the plugins of this machine, or nil.
func installed(cfgDir string) resolve.Plugins {
	if cfgDir == "" {
		return nil
	}
	return &plugin.Host{Dir: filepath.Join(cfgDir, "plugins"), ExeDir: exeDir(), Log: io.Discard}
}

// showPage opens the browser, or prints the address.
func showPage(url string, print bool, stdout io.Writer) int {
	if !print && openBrowser(url) == nil {
		return exitOK
	}
	fmt.Fprintln(stdout, url)
	return exitOK
}

// serveProject serves the page over a folder from this process until ctx
// ends. what names the folder; page is the part of the address after it.
func serveProject(ctx context.Context, o daemon.ProjectOptions, what, page string, port int, print bool, stdout, stderr io.Writer) int {
	o.OpenExternal, o.Log = openBrowser, io.Discard
	o.About = daemon.About{Version: version, WireProtocol: wireProtocol, PluginProtocol: pluginProtocol}
	if o.Source == nil {
		o.ConfigDir, _ = config.Dir()
	}
	p, err := daemon.NewProject(o)
	if err != nil {
		if errors.Is(err, daemon.ErrNoPlans) {
			err = fmt.Errorf("there are no plans of kalka in %s", what)
		}
		fmt.Fprintln(stderr, "view:", err)
		return exitProblems
	}
	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		fmt.Fprintln(stderr, "view:", err)
		return exitProblems
	}
	go func() {
		// The address is known once ServeProject took the listener.
		url := "http://" + ln.Addr().String() + "/?token=" + p.Token() + page
		fmt.Fprintf(stderr, "%s: serving %s, read only; stop with Ctrl-C\n", name.Binary, what)
		showPage(url, print, stdout)
	}()
	if err := p.ServeProject(ctx, ln); err != nil {
		fmt.Fprintln(stderr, "view:", err)
		return exitProblems
	}
	return exitOK
}
