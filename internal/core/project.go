package core

// A project folder (spec 14.1): documents kept with the code, usually a
// folder in a repository, shared and reviewed through it rather than by
// kalka. The node over one only reads: it has no identity, no teams and
// no network, writes nothing into the folder, and every action that would
// is refused with KindReadOnly.

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"path/filepath"
	"slices"
	"sync"

	"github.com/golbinski/kalka/internal/config"
	"github.com/golbinski/kalka/internal/store"
)

// ScopeProject is the scope of every document of a project folder.
const ScopeProject = "project"

// RoleReader is the role of every document of a project folder: it is
// read, never written, here.
const RoleReader = "reader"

// Project names the folder a project node reads.
type Project struct {
	// Name is the folder's name, as the page shows it.
	Name string `json:"name"`
	// Dir is the folder.
	Dir string `json:"dir"`
	// Home, when set, is the address of the kalka the project was opened
	// from, for the page's way back.
	Home string `json:"home,omitempty"`
	// Source, when set, is where the folder was read from.
	Source *ProjectSource `json:"source,omitempty"`
}

// ProjectSource is a folder of a repository on GitHub.
type ProjectSource struct {
	// Repo is owner/name, Path the folder in it, "" for its root.
	Repo string `json:"repo"`
	Path string `json:"path,omitempty"`
	// Commit is the full commit the files were read at.
	Commit string `json:"commit"`
	// URL is the folder at that commit, on GitHub.
	URL string `json:"url"`
	// Left are the files that were left out, each with the reason;
	// Truncated says that GitHub did not list them all.
	Left      []string `json:"left,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
}

// ErrReadOnly refuses an action in a project folder.
var ErrReadOnly = &Error{Kind: KindReadOnly, Msg: "a project folder is read only in kalka: change its documents in the repository and review them in a pull request"}

// OpenProject is the read-only node over a project folder. configDir, when
// set, is where plugins are found and their answers cached; the folder
// itself is never written.
func OpenProject(dir string, opts Options) (*Node, error) {
	st, err := store.Open(dir)
	if err != nil {
		return nil, err
	}
	// No identity: nothing is signed. A key is still needed by code that
	// computes the local peer id; this one lives only in memory.
	_, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	opts.Config = &config.Config{Folder: st.Dir()}
	n, err := newNodeOn(opts, key, st)
	if err != nil {
		return nil, err
	}
	n.project = &Project{Name: filepath.Base(st.Dir()), Dir: st.Dir()}
	n.read.readOnly = true
	return n, nil
}

// ProjectInfo is the project the node reads, nil for a daemon's node.
func (d *Node) ProjectInfo() *Project { return d.project }

// SetProjectHome records where the project was opened from.
func (d *Node) SetProjectHome(url string) {
	if d.project != nil {
		d.project.Home = url
	}
}

// SetProjectSource records where the project was read from. The folder is
// then a copy whose place says nothing to the reader.
func (d *Node) SetProjectSource(s ProjectSource) {
	if d.project != nil {
		d.project.Source = &s
	}
}

// HasDocuments reports whether the project folder holds a document of
// kalka's.
func (d *Node) HasDocuments() bool { return slices.ContainsFunc(d.Store.List(), kalkaDocument) }

// RunProject watches the project folder and forwards its changes to the
// page until ctx ends. It makes no connection.
func (d *Node) RunProject(ctx context.Context) error {
	if d.project == nil {
		return errors.New("not a project folder")
	}
	d.work, d.stopping = ctx, ctx
	d.refs.SetContext(ctx)
	d.issues.SetContext(ctx)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); d.forward(ctx) }()
	go func() { defer wg.Done(); _ = d.Store.Watch(ctx) }()
	d.markReady()
	<-ctx.Done()
	wg.Wait()
	return nil
}

// kalkaDocument reports whether a file of a project folder is one of
// kalka's: a kalka_ key or a typed block, or a file that does not parse.
// A repository's other Markdown (a README, a changelog) is left out of
// the lists.
func kalkaDocument(in store.Info) bool { return in.Kalka || in.ParseError != "" }
