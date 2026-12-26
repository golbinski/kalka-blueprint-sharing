// Package site knows the pages of the documentation site: which documents
// they are made of, in which order, and the examples and commands in them.
// tools/site writes the site's pages with it, and the tests hold what the
// pages say kalka prints to what it prints.
package site

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// Section is one of the site's sections, in the order of the menu.
type Section struct {
	Label  string
	Groups []Group
}

// Group holds pages of a section, under a label of its own unless it is "".
type Group struct {
	Label string
	Pages []Page
}

// Page is one page: its label in the menu, the document it shows and its
// address below the site's.
type Page struct {
	Label string
	File  string
	Slug  string
}

// CommandsPage is the one page with no document: the text of kalka --help.
const CommandsPage = "reference/commands"

// Sections lists every page of the site. A document in docs/start or
// docs/guide has to be here (Missing).
var Sections = []Section{
	{"Start", []Group{{"", []Page{
		{"What kalka finds", "docs/start/what-kalka-finds.md", ""},
		{"Install", "docs/install.md", "start/install"},
		{"Your first plan", "docs/start/first-plan.md", "start/first-plan"},
	}}}},
	{"Guide", []Group{
		{"On your own", []Page{
			{"Write a plan", "docs/guide/write-a-plan.md", "guide/write-a-plan"},
			{"Read a trace", "docs/guide/read-a-trace.md", "guide/read-a-trace"},
			{"Ask “what if”", "docs/what-if.md", "guide/what-if"},
			{"Check plans in CI", "docs/guide/ci.md", "guide/ci"},
			{"Work with an agent", "docs/agents.md", "guide/agents"},
			{"Describe an existing system", "docs/guide/existing-system.md", "guide/existing-system"},
			{"Explain it step by step", "docs/guide/walkthrough.md", "guide/walkthrough"},
			{"Learn from real projects", "docs/guide/samples.md", "guide/samples"},
			{"Show a plan to somebody", "docs/guide/share.md", "guide/share"},
			{"Share terms and invariants", "docs/guide/domains.md", "guide/domains"},
		}},
		{"As a team", []Page{
			{"Create a team", "docs/guide/team.md", "guide/team"},
			{"Publish and review", "docs/guide/review.md", "guide/review"},
			{"Release and approve", "docs/guide/release.md", "guide/release"},
			{"Use Jira", "docs/jira.md", "guide/jira"},
		}},
	}},
	{"Reference", []Group{{"", []Page{
		{"Writing blueprints", "docs/writing-blueprints.md", "reference/writing-blueprints"},
		{"The language", "docs/language.md", "reference/language"},
		{"Traces", "docs/trace.md", "reference/trace"},
		{"Documents", "docs/documents.md", "reference/documents"},
		{"Rules", "docs/rules.md", "reference/rules"},
		{"Errors and exit codes", "docs/errors.md", "reference/errors"},
		{"Commands", "", CommandsPage},
		{"Without the desktop app", "docs/headless.md", "reference/headless"},
		{"Host a rendezvous server", "docs/rendezvous.md", "reference/rendezvous"},
	}}}},
}

// Pages are the pages of all sections, in order.
func Pages() []Page {
	var out []Page
	for _, s := range Sections {
		for _, g := range s.Groups {
			out = append(out, g.Pages...)
		}
	}
	return out
}

// Walked are the pages written to be followed, whose examples are live and
// whose commands are run by the tests: those of Start and Guide.
func Walked() []Page {
	var out []Page
	for _, p := range Pages() {
		if !strings.HasPrefix(p.Slug, "reference/") {
			out = append(out, p)
		}
	}
	return out
}

// Missing says which documents of docs/start and docs/guide are on no page,
// and which pages have no document, in the repository root.
func Missing(root fs.FS) error {
	var listed, bad []string
	for _, p := range Pages() {
		if p.File == "" {
			continue
		}
		listed = append(listed, p.File)
		if _, err := fs.Stat(root, p.File); err != nil {
			bad = append(bad, p.File+" is listed and not there")
		}
	}
	for _, dir := range []string{"docs/start", "docs/guide"} {
		files, err := fs.ReadDir(root, dir)
		if err != nil {
			return err
		}
		for _, f := range files {
			if name := path.Join(dir, f.Name()); !slices.Contains(listed, name) {
				bad = append(bad, name+" is on no page; add it to internal/site/pages.go")
			}
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("%s", strings.Join(bad, "\n"))
	}
	return nil
}
