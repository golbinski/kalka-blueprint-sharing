package daemon

import (
	"context"
	"net/http"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// mountReleases serves publishing, releases and approval.
func (d *Daemon) mountReleases(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/publish", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string         `json:"path"`
			Team string         `json:"team"`
			Note string         `json:"note"`
			As   core.PublishAs `json:"as"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.PublishAs(q.Path, q.Team, q.Note, q.As)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/release", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path         string   `json:"path"`
			Note         string   `json:"note"`
			Incorporates []string `json:"incorporates"`
			TakeOver     bool     `json:"take_over"` // a team owner becomes the owner first (7.4)
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		release := d.Release
		if q.TakeOver {
			release = d.TakeOverRelease
		}
		res, err := release(q.Path, q.Note, q.Incorporates)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	// Approval (spec 6.18): releases unreleased edits, then appends the
	// approved entry; a team owner takes the document over first (7.4).
	mux.HandleFunc("POST /api/approve", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path         string   `json:"path"`
			Note         string   `json:"note"`
			Incorporates []string `json:"incorporates"`
			TakeOver     bool     `json:"take_over"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		approve := d.Approve
		if q.TakeOver {
			approve = d.TakeOverApprove
		}
		res, err := approve(q.Path, q.Note, q.Incorporates)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/delete", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path     string `json:"path"`
			TakeOver bool   `json:"take_over"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		del := d.Delete
		if q.TakeOver {
			del = d.TakeOverDelete
		}
		if err := del(q.Path); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("POST /api/archive", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path     string `json:"path"`
			Archived bool   `json:"archived"`
			TakeOver bool   `json:"take_over"` // a team owner becomes the owner first (7.4)
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		archive := d.Archive
		if q.TakeOver {
			archive = d.TakeOverArchive
		}
		if err := archive(q.Path, q.Archived); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, map[string]bool{"archived": q.Archived})
	})
}

// mountMeta serves the kalka_ keys.
func (d *Daemon) mountMeta(mux *http.ServeMux) {
	// The kalka_ keys (spec 6.20): Properties…, Undo, Track.
	mux.HandleFunc("POST /api/meta", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
			Undo bool   `json:"undo"`
			core.Meta
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		var res core.MetaResult
		var err error
		if q.Undo {
			res, err = d.UndoKeys(q.Path)
		} else {
			res, err = d.SetMeta(q.Path, q.Meta)
		}
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/track", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path    string   `json:"path"`
			Kind    string   `json:"kind"`
			Name    string   `json:"name"`
			Parents []string `json:"parents"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Track(q.Path, q.Kind, q.Name, q.Parents)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
}

// Publish publishes a document, or an update of it; as names its kind
// when publishing from Personal.
func (c *Client) Publish(ctx context.Context, path, team, note string, as core.PublishAs) (core.PublishResult, error) {
	var v core.PublishResult
	return v, c.do(ctx, http.MethodPost, "/api/publish", map[string]any{"path": path, "team": team, "note": note, "as": as}, &v)
}

// Meta changes a document's kalka_ keys, or with undo restores those
// edited by hand (spec 6.20).
func (c *Client) Meta(ctx context.Context, path string, m core.Meta, undo bool) (core.MetaResult, error) {
	var v core.MetaResult
	body := map[string]any{"path": path, "undo": undo, "parents": m.Parents, "set_parent": m.SetParent}
	if m.Issue != nil {
		body["issue"] = *m.Issue
	}
	return v, c.do(ctx, http.MethodPost, "/api/meta", body, &v)
}

// Track gives a Personal note its kind and parents.
func (c *Client) Track(ctx context.Context, path, kind, domain string, parents []string) (core.MetaResult, error) {
	var v core.MetaResult
	return v, c.do(ctx, http.MethodPost, "/api/track", map[string]any{"path": path, "kind": kind, "name": domain, "parents": parents}, &v)
}

// Release releases the next version of a domain document.
func (c *Client) Release(ctx context.Context, path, note string, incorporates []string) (core.PublishResult, error) {
	var v core.PublishResult
	return v, c.do(ctx, http.MethodPost, "/api/release", map[string]any{"path": path, "note": note, "incorporates": incorporates}, &v)
}

// Delete deletes a published document for the team.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, "/api/delete", map[string]string{"path": path}, nil)
}

// Archive archives or unarchives a blueprint (spec 10.5).
func (c *Client) Archive(ctx context.Context, path string, archived bool) error {
	return c.do(ctx, http.MethodPost, "/api/archive", map[string]any{"path": path, "archived": archived}, nil)
}

// Approve releases unreleased edits and approves the latest release
// (spec 6.18).
func (c *Client) Approve(ctx context.Context, path, note string, incorporates []string) (core.ApproveResult, error) {
	var v core.ApproveResult
	return v, c.do(ctx, http.MethodPost, "/api/approve", map[string]any{"path": path, "note": note, "incorporates": incorporates}, &v)
}
