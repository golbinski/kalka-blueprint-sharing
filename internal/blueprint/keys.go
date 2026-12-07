package blueprint

import (
	"slices"
	"strings"

	"github.com/golbinski/kalka/internal/name"
)

// The kalka_ keys are kalka's (spec 6.2): set through commands and app
// controls only, never by hand. Every other key passes through.

// releaseWritten are the keys a release writes itself, so a hand edit of
// one is overwritten, not refused.
var releaseWritten = []string{KeyVersion, name.FrontmatterOwner, KeyTeam}

// IsKalkaKey reports a key of the administrative layer.
func IsKalkaKey(key string) bool { return strings.HasPrefix(key, name.Product+"_") }

// KalkaKeys maps each kalka_ key of the frontmatter to its value.
func (f *Frontmatter) KalkaKeys() map[string]string {
	out := map[string]string{}
	if f == nil {
		return out
	}
	for i := 1; i < len(f.Lines)-1; i++ {
		if m := fmKeyRe.FindStringSubmatch(content(f.Lines[i])); m != nil && IsKalkaKey(m[1]) {
			out[m[1]] = scalar(m[2])
		}
	}
	return out
}

// KeyEdits lists, sorted, the kalka_ keys whose value in live differs
// from released, added and removed ones included: hand edits, which a
// release refuses (kalka-key-edited). The keys a release writes itself
// are left out.
func KeyEdits(live, released *Document) []string {
	a, b := live.fm.KalkaKeys(), released.fm.KalkaKeys()
	var out []string
	for k, v := range a {
		if w, ok := b[k]; (!ok || w != v) && !slices.Contains(releaseWritten, k) {
			out = append(out, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok && !slices.Contains(releaseWritten, k) {
			out = append(out, k)
		}
	}
	slices.Sort(out)
	return out
}

// RestoreKeys sets the given keys of d back to their values in released,
// removing those it does not have. The raw value is copied, quotes and
// comment kept, so the plan comes back byte for byte.
func (d *Document) RestoreKeys(released *Document, keys []string) {
	for _, k := range keys {
		i := -1
		if released.fm != nil {
			i = released.fm.find(k)
		}
		if i < 0 {
			d.DeleteFrontmatter(k)
			continue
		}
		_, raw, _ := strings.Cut(strings.TrimRight(content(released.fm.Lines[i]), " \t"), ":")
		d.SetFrontmatter(k, strings.TrimSpace(raw))
	}
}
