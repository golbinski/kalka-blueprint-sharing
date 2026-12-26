package daemon

import (
	"context"
	"net/http"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// mountAdoption serves proposals on a domain and what its owner decides.
func (d *Daemon) mountAdoption(mux *http.ServeMux) {
	// Adoption (spec 6.21): proposals and the owner's decisions.
	mux.HandleFunc("POST /api/propose", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Domain    string `json:"domain"`
			Text      string `json:"text"`
			Blueprint string `json:"blueprint"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		if q.Blueprint != "" {
			lines, err := d.ProposeFrom(q.Blueprint)
			if err != nil {
				api.Fail(w, http.StatusBadRequest, err)
				return
			}
			api.WriteJSON(w, http.StatusOK, map[string]any{"proposed": lines})
			return
		}
		path, err := d.ResolveDomain(q.Domain)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Propose(path, q.Text)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/adopt/sources", api.Get(http.StatusBadRequest, func(r *http.Request) (any, error) { return d.AdoptSources(r.URL.Query().Get("path")) }))
	mux.HandleFunc("POST /api/adopt", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			core.AdoptRequest
			Domain string `json:"domain"`
			From   string `json:"from"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		if q.Path == "" {
			path, err := d.ResolveDomain(q.Domain)
			if err != nil {
				api.Fail(w, http.StatusBadRequest, err)
				return
			}
			q.Path = path
		}
		var res core.AdoptResult
		var err error
		if q.From != "" {
			res, err = d.AdoptFrom(q.AdoptRequest, q.From)
		} else {
			res, err = d.Adopt(q.AdoptRequest)
		}
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/found", func(w http.ResponseWriter, r *http.Request) {
		var q core.FoundRequest
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Found(q)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
}

// ProposeDirect files a direct proposal on a domain (spec 6.21).
func (c *Client) ProposeDirect(ctx context.Context, domain, text string) (core.ProposeResult, error) {
	var v core.ProposeResult
	return v, c.do(ctx, http.MethodPost, "/api/propose", map[string]any{"domain": domain, "text": text}, &v)
}

// ProposeBlueprint writes the missing proposals of an approved blueprint.
func (c *Client) ProposeBlueprint(ctx context.Context, path string) ([]core.ProposeLine, error) {
	var v struct {
		Proposed []core.ProposeLine `json:"proposed"`
	}
	err := c.do(ctx, http.MethodPost, "/api/propose", map[string]any{"blueprint": path}, &v)
	return v.Proposed, err
}

// Adopt writes the domain owner's decision on a proposal, or with from
// proposes an approved blueprint and decides together.
func (c *Client) Adopt(ctx context.Context, domain string, req core.AdoptRequest, from string) (core.AdoptResult, error) {
	var v core.AdoptResult
	return v, c.do(ctx, http.MethodPost, "/api/adopt", map[string]any{"domain": domain, "proposal": req.Proposal, "adopt": req.Adopt, "decline": req.Decline, "all": req.All, "from": from}, &v)
}

// Found answers a request to found a subdomain (spec 6.21).
func (c *Client) Found(ctx context.Context, req core.FoundRequest) (core.FoundResult, error) {
	var v core.FoundResult
	return v, c.do(ctx, http.MethodPost, "/api/found", req, &v)
}
