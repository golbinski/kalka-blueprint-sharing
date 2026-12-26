package site

import (
	"fmt"
	"io/fs"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strings"
)

var (
	htmlLink = regexp.MustCompile(`<a\s[^>]*?href="([^"]*)"`)
	htmlID   = regexp.MustCompile(`\sid="([^"]*)"`)
	template = regexp.MustCompile(`(?s)<template.*?</template>`)
	unescape = strings.NewReplacer("&amp;", "&", "&#38;", "&", "&quot;", `"`, "&#39;", "'")
)

// Follow follows every link of the built site's pages that stays on the
// site, also to a heading, and says which lead nowhere.
func Follow(built fs.FS) ([]string, error) {
	ids := map[string]map[string]bool{}
	hrefs := map[string][]string{}
	err := fs.WalkDir(built, ".", func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || path.Ext(name) != ".html" {
			return err
		}
		raw, err := fs.ReadFile(built, name)
		if err != nil {
			return err
		}
		// The drawings are pages of their own, inside a template.
		text := template.ReplaceAllString(string(raw), "")
		ids[name] = map[string]bool{"": true, "_top": true}
		for _, m := range htmlID.FindAllStringSubmatch(text, -1) {
			ids[name][unescape.Replace(m[1])] = true
		}
		for _, m := range htmlLink.FindAllStringSubmatch(text, -1) {
			hrefs[name] = append(hrefs[name], unescape.Replace(m[1]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var bad []string
	n := 0
	for from, list := range hrefs {
		for _, h := range list {
			u, err := url.Parse(h)
			if err != nil {
				bad = append(bad, fmt.Sprintf("%s: %s: %v", from, h, err))
				continue
			}
			if rest, ok := strings.CutPrefix(h, Address); ok {
				// The documents name the site's pages in full, for GitHub.
				if u, err = url.Parse(Base + rest); err != nil {
					bad = append(bad, fmt.Sprintf("%s: %s: %v", from, h, err))
					continue
				}
			}
			if u.Scheme != "" || u.Host != "" {
				continue
			}
			n++
			to := from
			if u.Path != "" {
				rel, ok := strings.CutPrefix(u.Path+"/", Base)
				if !ok {
					bad = append(bad, fmt.Sprintf("%s: %s is not below %s", from, h, Base))
					continue
				}
				to = strings.Trim(rel, "/")
				if path.Ext(to) == "" {
					to = path.Join(to, "index.html")
				}
			}
			if _, err := fs.Stat(built, to); err != nil {
				bad = append(bad, fmt.Sprintf("%s: %s: there is no %s", from, h, to))
			} else if ids[to] != nil && !ids[to][u.Fragment] && !strings.HasPrefix(u.Fragment, "/") { // #/… is a page inside kalka view
				bad = append(bad, fmt.Sprintf("%s: %s: %s has no #%s", from, h, to, u.Fragment))
			}
		}
	}
	if n < 100 {
		bad = append(bad, fmt.Sprintf("only %d links read: is this the built site?", n))
	}
	sort.Strings(bad)
	return bad, nil
}
