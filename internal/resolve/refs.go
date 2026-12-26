package resolve

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	bp "github.com/golbinski/kalka/internal/blueprint"
	"github.com/golbinski/kalka/internal/plugin"
)

// Cache lifetimes: spec 10.3 for results; failures are retried sooner.
var (
	RefTTL     = 5 * time.Minute
	RefFailTTL = time.Minute
)

// RefView is a reference as the reader's plugins resolved it. Resolved
// content is shown, never written to the file or sent to peers.
type RefView struct {
	Ref     string `json:"ref"`
	Scheme  string `json:"scheme,omitempty"`
	Payload string `json:"payload,omitempty"`
	// Plugin names the executable that answered.
	Plugin string `json:"plugin,omitempty"`
	// Direct says that kalka reads the reference itself, with no plugin;
	// Plugin then names where.
	Direct  bool `json:"direct,omitempty"`
	Pending bool `json:"pending,omitempty"`
	plugin.Result
}

// Refs resolves references in the background and keeps the results,
// keyed by ref and frontmatter hash (spec 10.3). The document view never
// waits for a plugin: it shows what is known and a "resolving" state, and
// the UI is told when more is known. A slow or broken plugin therefore
// cannot affect the UI (spec 10).
type Refs struct {
	plugins Plugins
	now     func() time.Time
	ctx     context.Context

	mu       sync.Mutex
	entries  map[string]refEntry
	inflight map[string]bool
	// gen counts the changes of each scheme's plugin settings: a batch
	// started before a change stores nothing (spec 10.6).
	gen map[string]uint64
}

type refEntry struct {
	view  RefView
	until time.Time
}

func NewRefs(p Plugins, now func() time.Time) *Refs {
	return &Refs{plugins: p, now: now, ctx: context.Background(), entries: map[string]refEntry{}, inflight: map[string]bool{}, gen: map[string]uint64{}}
}

// SetContext gives the context plugin calls run in: they end with it. It is
// set before the first look.
func (c *Refs) SetContext(ctx context.Context) { c.ctx = ctx }

// ForgetScheme drops every result of the scheme, and the results of the
// batches still running for it.
func (c *Refs) ForgetScheme(scheme string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.gen[scheme]++
	for k, e := range c.entries {
		if e.view.Scheme == scheme {
			delete(c.entries, k)
		}
	}
}

func fmHash(doc *bp.Document) string {
	inner := ""
	if fm := doc.Frontmatter(); fm != nil {
		inner = fm.Inner()
	}
	sum := sha256.Sum256([]byte(inner))
	return hex.EncodeToString(sum[:8])
}

// Lookup returns a view for every ref. Refs that need a plugin call are
// resolved in the background, one batch per scheme; done runs when a
// batch has finished.
func (c *Refs) Lookup(doc *bp.Document, refs []string, done func()) map[string]RefView {
	out := map[string]RefView{}
	h := fmHash(doc)
	missing := map[string][]plugin.Ref{} // scheme -> refs to fetch
	_, direct := c.plugins.(Direct)
	pluginName, reason := map[string]string{}, map[string]string{}
	now := c.now()

	c.mu.Lock()
	for _, r := range refs {
		scheme, payload, ok := bp.PluginRef(r)
		v := RefView{Ref: r, Scheme: scheme, Payload: payload, Direct: direct}
		v.Result.Ref = r
		switch {
		case !ok:
			v.Error = "not a plugin reference"
		case c.plugins == nil:
			v.Error = fmt.Sprintf("no plugin installed for %s:", scheme)
		default:
			k := h + "\x00" + r
			if e, ok := c.entries[k]; ok && now.Before(e.until) {
				v = e.view
				break
			}
			name, found := pluginName[scheme]
			if !found {
				// Finding is cheap and not cached: a plugin installed
				// now is used on the next look.
				p, err := c.plugins.Find(scheme)
				if err == nil {
					name = strings.TrimSuffix(strings.TrimSuffix(filepath.Base(p), ".exe"), ".cmd")
				} else if errors.Is(err, ErrNotHere) {
					reason[scheme] = err.Error()
				}
				pluginName[scheme] = name
			}
			if name == "" {
				v.Error = fmt.Sprintf("no plugin installed for %s:", scheme)
				if r := reason[scheme]; r != "" {
					v.Error = r
				}
				break
			}
			v.Plugin, v.Pending, v.Error = name, true, "resolving…"
			if !c.inflight[k] {
				c.inflight[k] = true
				missing[scheme] = append(missing[scheme], plugin.Ref{Ref: r, Payload: payload})
			}
		}
		out[r] = v
	}
	c.mu.Unlock()

	if len(missing) == 0 {
		return out
	}
	fm := doc.Frontmatter().Map()
	c.mu.Lock()
	gens := map[string]uint64{}
	for scheme := range missing {
		gens[scheme] = c.gen[scheme]
	}
	c.mu.Unlock()
	for scheme, batch := range missing {
		go func() {
			res := c.plugins.Resolve(c.ctx, scheme, fm, batch)
			at := c.now()
			c.mu.Lock()
			stale := c.gen[scheme] != gens[scheme]
			for i, r := range res {
				k := h + "\x00" + batch[i].Ref
				delete(c.inflight, k)
				if stale {
					continue
				}
				ttl := RefTTL
				if !r.OK {
					ttl = RefFailTTL
				}
				_, payload, _ := bp.PluginRef(batch[i].Ref)
				r.Ref = batch[i].Ref
				c.entries[k] = refEntry{view: RefView{Ref: batch[i].Ref, Scheme: scheme, Payload: payload, Plugin: pluginName[scheme], Direct: direct, Result: r}, until: at.Add(ttl)}
			}
			// Drop expired entries now and then.
			for k, e := range c.entries {
				if at.After(e.until) {
					delete(c.entries, k)
				}
			}
			c.mu.Unlock()
			if done != nil {
				done()
			}
		}()
	}
	return out
}
