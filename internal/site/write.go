package site

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"strings"
)

// Repo is where the source of the pages is.
const Repo = "https://github.com/golbinski/kalka"

// Base is the path the site is served below.
const Base = "/kalka/"

// Address is the site as the documents name it.
const Address = "https://golbinski.github.io" + Base

// Example is a live example of the site, as its page holds it.
type Example struct {
	ID     string   `json:"id"`
	Name   string   `json:"name"`
	Text   string   `json:"text"`
	Beside []string `json:"beside"`
	Checked
}

// Written is the site's content: the pages by their path in the content
// folder, the menu, and the examples.
type Written struct {
	Pages    map[string]string
	Menu     []MenuEntry
	Examples []Example
}

// MenuEntry is an entry of the menu as Starlight reads it.
type MenuEntry struct {
	Label string      `json:"label"`
	Link  string      `json:"link,omitempty"`
	Items []MenuEntry `json:"items,omitempty"`
}

// Write makes the site's pages from the repository's documents. Links to
// what is not on the site go to GitHub at ref, a tag or a branch. version
// is the released version, "" for none: a script that pins kalka then
// name it. help is what kalka --help prints.
func Write(root fs.FS, ref, version, help string) (*Written, error) {
	if err := Missing(root); err != nil {
		return nil, err
	}
	w := &Written{Pages: map[string]string{}}
	at := map[string]Page{}
	for _, p := range Pages() {
		at[p.File] = p
	}
	live := map[string]bool{}
	for _, p := range Walked() {
		live[p.File] = true
	}
	for _, s := range Sections {
		sec := MenuEntry{Label: s.Label}
		for _, g := range s.Groups {
			var items []MenuEntry
			for _, p := range g.Pages {
				link := "/" + p.Slug + "/"
				if p.Slug == "" {
					link = "/"
				}
				items = append(items, MenuEntry{Label: p.Label, Link: link})
				text, edit := commandsPage(help), Repo+"/edit/main/internal/cli/main.go"
				if p.File != "" {
					raw, err := fs.ReadFile(root, p.File)
					if err != nil {
						return nil, err
					}
					text, edit = strings.ReplaceAll(string(raw), "\r\n", "\n"), Repo+"/edit/main/"+p.File
				}
				if version != "" {
					text = download.ReplaceAllString(text, "${1}"+version)
				}
				page, ex, err := convert(p, text, edit, ref, root, at, live[p.File])
				if err != nil {
					return nil, fmt.Errorf("%s: %w", p.File, err)
				}
				name := p.Slug
				if name == "" {
					name = "index"
				}
				w.Pages[name+".md"] = page
				w.Examples = append(w.Examples, ex...)
			}
			if g.Label == "" {
				sec.Items = append(sec.Items, items...)
			} else {
				sec.Items = append(sec.Items, MenuEntry{Label: g.Label, Items: items})
			}
		}
		w.Menu = append(w.Menu, sec)
	}
	return w, nil
}

// download is the version a script on a page pins.
var download = regexp.MustCompile(`(?m)^( *v=)\d+\.\d+\.\d+$`)

func commandsPage(help string) string {
	return "# Commands\n\nWhat `kalka --help` prints. How a command ends is in [Errors and exit codes](docs/errors.md#exit-codes).\n\n```text\n" + strings.TrimRight(help, "\n") + "\n```\n"
}

var (
	mdLink   = regexp.MustCompile(`(\]\()([^)\s]+)(\))`)
	codeSpan = regexp.MustCompile("`[^`]*`")
)

func convert(p Page, text, edit, ref string, root fs.FS, at map[string]Page, live bool) (string, []Example, error) {
	blocks := Blocks(text)
	lines := strings.Split(text, "\n")
	if !strings.HasPrefix(lines[0], "# ") {
		return "", nil, fmt.Errorf("it does not start with its title")
	}
	title := plain(strings.TrimPrefix(lines[0], "# "))
	inside := make([]bool, len(lines))
	for _, b := range blocks {
		for i := b.First; i <= b.Last && i < len(lines); i++ {
			inside[i] = true
		}
	}
	for i := range lines {
		if inside[i] || strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
			continue
		}
		var err error
		lines[i], err = links(lines[i], p, ref, root, at)
		if err != nil {
			return "", nil, err
		}
	}
	var ex []Example
	if live {
		for _, b := range blocks {
			if !b.Live() {
				continue
			}
			id := fmt.Sprintf("%s-%d", strings.ReplaceAll(cmpOr(p.Slug, "index"), "/", "-"), len(ex)+1)
			ex = append(ex, Example{ID: id, Name: b.Name(), Text: b.Body})
			for i := b.First; i <= b.Last; i++ {
				lines[i] = "\x00"
			}
			// On two lines, Markdown leaves them alone.
			lines[b.First] = `<kalka-example data-id="` + id + "\">\n</kalka-example>"
		}
		for i := range ex {
			ex[i].Beside = []string{}
			for j := range ex {
				if ex[j].Name != ex[i].Name {
					ex[i].Beside = append(ex[i].Beside, ex[j].Text)
				}
			}
			ex[i].Checked = Check(ex[i].Name, ex[i].Text, ex[i].Beside)
		}
	}
	var body []string
	for _, l := range lines[1:] {
		if l != "\x00" {
			body = append(body, l)
		}
	}
	about := ""
	for _, l := range strings.Split(strings.TrimLeft(strings.Join(strings.Split(text, "\n")[1:], "\n"), "\n"), "\n") {
		if l == "" {
			break
		}
		about += " " + l
	}
	front := fmt.Sprintf("---\ntitle: %s\ndescription: %s\neditUrl: %s\n", quote(title), quote(plain(strings.TrimSpace(about))), edit)
	if len(ex) > 0 {
		// The drawing stands beside its plan, and needs the room.
		front += "tableOfContents: false\n"
	}
	front += "---\n"
	return front + strings.Join(body, "\n"), ex, nil
}

func cmpOr(a, b string) string {
	if a == "" {
		return b
	}
	return a
}

// links turns the links of a line into the site's own, or into ones to
// GitHub at ref. What stands in a code span is no link.
func links(l string, p Page, ref string, root fs.FS, at map[string]Page) (string, error) {
	spans := codeSpan.FindAllStringIndex(l, -1)
	var fail error
	out, last := "", 0
	for _, m := range mdLink.FindAllStringSubmatchIndex(l, -1) {
		to := l[m[4]:m[5]]
		in := false
		for _, s := range spans {
			in = in || s[0] < m[4] && m[4] < s[1]
		}
		if in || strings.Contains(to, "://") || strings.HasPrefix(to, "mailto:") {
			continue
		}
		file, frag, _ := strings.Cut(to, "#")
		if file != "" {
			file = path.Join(path.Dir(p.File), file)
		} else {
			file = p.File
		}
		if frag != "" {
			frag = "#" + frag
		}
		now := ""
		if q, ok := at[file]; ok && file != "" {
			now = Base
			if q.Slug != "" {
				now += q.Slug + "/"
			}
			if q == p && frag != "" {
				now = ""
			}
			now += frag
		} else {
			st, err := fs.Stat(root, file)
			if err != nil {
				fail = fmt.Errorf("%s leads nowhere", to)
				continue
			}
			kind := "blob"
			if st.IsDir() {
				kind = "tree"
			}
			now = Repo + "/" + kind + "/" + ref + "/" + file + frag
		}
		out += l[last:m[4]] + now
		last = m[5]
	}
	return out + l[last:], fail
}

// plain is Markdown's text without its marks.
func plain(s string) string {
	s = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`).ReplaceAllString(s, "$1")
	return strings.NewReplacer("`", "", "**", "", "*", "").Replace(s)
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
