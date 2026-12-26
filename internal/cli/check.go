package cli

import (
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/check"
	"github.com/golbinski/kalka/internal/config"
	"github.com/golbinski/kalka/internal/docfolder"
	"github.com/golbinski/kalka/internal/plugin"
	"github.com/golbinski/kalka/internal/rules"
)

// Exit codes of kalka check (spec 12.4).
const (
	checkClean    = 0
	checkErrors   = 1
	checkWarnings = 2
	checkUsage    = exitUsage
)

// checkOutput is the --json output: byte-identical for the same input,
// kalka version (spec 6.17).
type checkOutput struct {
	Kalka   string      `json:"kalka"`
	Files   []checkFile `json:"files"`
	Summary counts      `json:"summary"`
}

type checkFile struct {
	File        string       `json:"file"`
	Diagnostics []bp.Problem `json:"diagnostics"`
	Traces      []traceInfo  `json:"traces,omitempty"`
	// Walkthroughs are the stories told of them, with what each stop finds.
	Walkthroughs []check.Walkthrough `json:"walkthroughs,omitempty"`
	missing      bool                // there is no such file
	kalka        bool                // it has a kalka_ key or a typed block
}

// counts are the diagnostics by severity (spec 6.17).
type counts struct {
	Blocking  int `json:"blocking"`
	Errors    int `json:"errors"`
	Warnings  int `json:"warnings"`
	Unchecked int `json:"unchecked"`
	Notes     int `json:"notes"`
}

func (c *counts) add(p bp.Problem) {
	switch p.Severity {
	case bp.Blocking:
		c.Blocking++
	case bp.Error:
		c.Errors++
	case bp.Warning:
		c.Warnings++
	case bp.Unchecked:
		c.Unchecked++
	default:
		c.Notes++
	}
}

// exit is check's exit code for these counts (spec 12.4): 1 for blocking
// or errors (and warnings with --strict), 2 for warnings, else 0.
func (c counts) exit(strict bool) int {
	switch {
	case c.Blocking+c.Errors > 0, c.Warnings > 0 && strict:
		return checkErrors
	case c.Warnings > 0:
		return checkWarnings
	}
	return checkClean
}

// closing is the last line of check, on standard error: what was checked,
// and how much of what was printed is what (spec 12.4). It is empty where
// no named file exists, which a diagnostic says already.
func closing(paths []string, files []checkFile, said check.Printed) string {
	if len(files) == 0 {
		return "No Markdown files in " + strings.Join(paths, ", ") + ": nothing was checked"
	}
	n, kalka := 0, false
	for _, f := range files {
		if !f.missing {
			n++
		}
		kalka = kalka || f.kalka
	}
	if n == 0 {
		return ""
	}
	what := said.Counts()
	switch {
	case what != "":
	case !kalka:
		what = "none has a kalka key or block"
	default:
		what = "no problems"
	}
	return plural(n, "file") + " checked: " + what
}

// explainRule prints what a rule means, by its name or id, or a class of a
// trace's divergences, which has a name alone.
func explainRule(name string, asJSON bool, stdout, stderr io.Writer) int {
	if r, ok := rules.Lookup(name); ok {
		if asJSON {
			writeJSON(stdout, r)
		} else {
			fmt.Fprint(stdout, rules.Explain(r))
		}
		return checkClean
	}
	var names []string
	for _, c := range bp.Classes {
		if strings.EqualFold(c.Name, name) {
			if asJSON {
				writeJSON(stdout, c)
			} else {
				fmt.Fprintf(stdout, "%s, a divergence of a trace\n\n%s\n", c.Name, c.Meaning)
			}
			return checkClean
		}
		names = append(names, c.Name)
	}
	for _, r := range rules.All() {
		names = append(names, r.Name)
	}
	hint := "it takes a name or an id, such as " + rules.UnknownStep + " or " + rules.Must(rules.UnknownStep).ID
	if like := bp.Similar(name, names); len(like) > 0 {
		hint = "did you mean " + strings.Join(like, " or ") + "?"
	}
	fmt.Fprintf(stderr, "check: --explain knows no %s; %s\n", name, hint)
	return checkUsage
}

// traceInfo is a trace block for agents: where it is, whether it is
// valid, and the divergences computed from its graph (spec 6.10).
type traceInfo struct {
	Index       int             `json:"index"`
	Line        int             `json:"line"`
	Section     string          `json:"section,omitempty"`
	Title       string          `json:"title,omitempty"`
	Valid       bool            `json:"valid"`
	Lanes       []string        `json:"lanes,omitempty"`
	Nodes       int             `json:"nodes"`
	Divergences []bp.Divergence `json:"divergences"`
	lines       map[string]int  // each step's line
}

func cmdCheck(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "machine-readable output")
	verbose := fs.Bool("verbose", false, "also print notes and the expanded steps")
	explain := fs.String("explain", "", "print what a rule means, why it exists, and examples")
	strict := fs.Bool("strict", false, "warnings fail as errors do")
	withPlugins := fs.Bool("with-plugins", false, "resolve reference targets with the installed plugins")
	domain := fs.String("domain", "", "a document or a folder to read domain versions and plan nodes from (default the local folder)")
	base := fs.String("base", "", "a commit: also say what changed since in the domains a project folder's plans use, and in the steps their walkthroughs show (needs git)")
	hook := fs.Bool("hook", false, "after an agent's edit: read the tool's JSON from standard input and tell the agent the errors of the file")
	paths, err := parseInterspersed(fs, args)
	if err != nil {
		return checkUsage
	}
	if *hook {
		return cmdCheckHook(stdin, stdout)
	}
	if *explain != "" {
		return explainRule(*explain, *asJSON, stdout, stderr)
	}
	if len(paths) == 0 {
		fmt.Fprintln(stderr, "check: name at least one file or folder")
		return checkUsage
	}
	files, err := expandPaths(paths)
	if err != nil {
		fmt.Fprintln(stderr, "check:", err)
		return checkUsage
	}
	folder := checkFolder(*domain, files)
	opt := check.Options{Domains: folder.Tree(), Docs: folder}
	was := func(string) *bp.Document { return nil }
	if *base != "" {
		roots := paths
		if *domain != "" {
			roots = append([]string{*domain}, paths...)
		}
		dir, at, err := baseTree(*base, roots)
		if err != nil {
			fmt.Fprintln(stderr, "check: --base:", err)
			return checkUsage
		}
		defer os.RemoveAll(dir)
		before := docfolder.New(dir)
		opt.Base, opt.BaseName = before.Tree(), *base
		was = func(path string) *bp.Document { return wasAt(path, at, before) }
	}
	if *withPlugins {
		dir, _ := config.Dir()
		opt.Plugins = &plugin.Host{Dir: filepath.Join(dir, "plugins"), ExeDir: exeDir(), Log: io.Discard}
	}
	out := checkOutput{Kalka: version, Files: []checkFile{}}
	var said check.Printed
	for _, f := range files {
		opt.Was = was(f)
		cf := checkPath(f, opt)
		for _, p := range cf.Diagnostics {
			out.Summary.add(p)
			if *asJSON || (p.Severity == bp.Note && !*verbose && !(*base != "" && (p.Rule == rules.DomainNewer || p.Rule == rules.StopOlderThanStep))) {
				continue
			}
			said.Problem(stdout, f, p)
		}
		if !*asJSON {
			for _, t := range cf.Traces {
				for _, d := range t.Divergences {
					if d.Quiet() && !*verbose {
						continue
					}
					said.Divergence(stdout, f, t.lines[d.Node], d)
				}
			}
		}
		out.Files = append(out.Files, cf)
	}
	if *asJSON {
		writeJSON(stdout, out)
	} else if line := closing(paths, out.Files, said); line != "" {
		fmt.Fprintln(stderr, line)
	}
	return out.Summary.exit(*strict)
}

// checkFolder is where domain versions and plan nodes are read: the files
// checked, and --domain, else the local folder when one is set up (spec
// 12.4).
func checkFolder(flagged string, files []string) *docfolder.Folder {
	roots := []string{}
	if flagged != "" {
		roots = append(roots, flagged)
	} else if cfg, err := config.Load(); err == nil && cfg.Folder != "" {
		if st, err := os.Stat(cfg.Folder); err == nil && st.IsDir() {
			roots = append(roots, cfg.Folder)
		}
	}
	f := docfolder.New(roots...)
	for _, p := range files {
		f.Add(p)
	}
	return f
}

// expandPaths turns folders into the *.md files under them, leaving out
// dot-directories and domain snapshots, in path order.
func expandPaths(paths []string) ([]string, error) {
	var out []string
	for _, p := range paths {
		st, err := os.Stat(p)
		if err != nil || !st.IsDir() {
			out = append(out, p) // a missing file is a diagnostic (file-unreadable)
			continue
		}
		var found []string
		err = filepath.WalkDir(p, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if path != p && strings.HasPrefix(d.Name(), ".") {
					return filepath.SkipDir
				}
				return nil
			}
			if strings.EqualFold(filepath.Ext(path), ".md") {
				found = append(found, path)
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
		sort.Strings(found)
		out = append(out, found...)
	}
	return out, nil
}

// checkPath runs the checker on one file.
func checkPath(path string, opt check.Options) checkFile {
	cf := checkFile{File: filepath.ToSlash(path), Diagnostics: []bp.Problem{}}
	raw, err := os.ReadFile(path)
	if err == nil && len(raw) > bp.MaxFile {
		err = bp.ErrTooLarge
	}
	var doc *bp.Document
	if err == nil {
		doc, err = bp.Parse(raw)
	}
	cf.kalka = kalkaFile(raw)
	if err != nil {
		msg := err.Error()
		if os.IsNotExist(err) {
			msg, cf.missing = "no such file", true
		}
		cf.Diagnostics = append(cf.Diagnostics, bp.NewProblem(rules.FileUnreadable, 0, msg))
		return cf
	}
	res := check.Document(doc, opt)
	cf.Diagnostics, cf.Walkthroughs = res.Problems, res.Walkthroughs
	for i, t := range doc.Traces() {
		ti := traceInfo{Index: t.Index, Line: t.Line, Section: t.Section, Title: t.Title, Valid: t.Valid(),
			Lanes: t.Lanes, Nodes: len(t.Nodes), Divergences: res.Divergences[i]}
		ti.lines = map[string]int{}
		for _, n := range t.Nodes {
			ti.lines[n.ID] = n.Line
		}
		if ti.Divergences == nil {
			ti.Divergences = []bp.Divergence{}
		}
		cf.Traces = append(cf.Traces, ti)
	}
	return cf
}
