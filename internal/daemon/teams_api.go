package daemon

import (
	"context"
	"net/http"
	"net/url"
	"time"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// TeamRequest is the body of the roster endpoints. Team is a name or a
// hash; "-" or empty means the only team held.
type TeamRequest struct {
	Name    string `json:"name,omitempty"`
	Email   string `json:"email,omitempty"`
	Owner   *bool  `json:"owner,omitempty"`
	Expires string `json:"expires,omitempty"` // a Go duration, e.g. 72h
	Token   string `json:"token,omitempty"`
}

func teamRef(r *http.Request) string {
	if t := r.PathValue("team"); t != "-" {
		return t
	}
	return ""
}

// mountTeams serves teams and their members.
func (d *Daemon) mountTeams(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/teams", func(w http.ResponseWriter, _ *http.Request) { api.WriteJSON(w, http.StatusOK, d.Teams()) })
	mux.HandleFunc("POST /api/teams", d.teamCall(func(_ *http.Request, q TeamRequest) (any, error) { return d.CreateTeam(q.Name) }))
	mux.HandleFunc("GET /api/teams/{team}", api.Get(http.StatusNotFound, func(r *http.Request) (any, error) { return d.Team(teamRef(r)) }))
	mux.HandleFunc("POST /api/teams/{team}/invites", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) {
		var ttl time.Duration
		if q.Expires != "" {
			var err error
			if ttl, err = time.ParseDuration(q.Expires); err != nil {
				return nil, err
			}
		}
		return d.Invite(teamRef(r), q.Email, ttl)
	}))
	mux.HandleFunc("DELETE /api/invites/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := d.CancelInvite(r.PathValue("id")); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("GET /api/teams/{team}/deps", api.Get(http.StatusBadRequest, func(r *http.Request) (any, error) { return d.TeamDeps(teamRef(r)) }))
	mux.HandleFunc("GET /api/teams/{team}/removal", api.Get(http.StatusBadRequest, func(r *http.Request) (any, error) { return d.RemovalPreview(teamRef(r), r.URL.Query().Get("email")) }))
	mux.HandleFunc("POST /api/teams/{team}/remove", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) { return d.Remove(teamRef(r), q.Email) }))
	mux.HandleFunc("POST /api/teams/{team}/owners", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) {
		return d.SetOwner(teamRef(r), q.Email, q.Owner == nil || *q.Owner)
	}))
	mux.HandleFunc("POST /api/teams/{team}/replicate", func(w http.ResponseWriter, r *http.Request) {
		team, err := d.TeamHash(teamRef(r))
		if err != nil {
			api.Fail(w, http.StatusNotFound, err)
			return
		}
		st, err := d.ReplicateNow(r.Context(), team)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, st)
	})
}

func (d *Daemon) teamCall(f func(*http.Request, TeamRequest) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q TeamRequest
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		v, err := f(r, q)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, v)
	}
}

func teamPath(team string) string {
	if team == "" {
		team = "-"
	}
	return "/api/teams/" + url.PathEscape(team)
}

// Teams lists the teams held.
func (c *Client) Teams(ctx context.Context) ([]core.TeamView, error) {
	var v []core.TeamView
	return v, c.do(ctx, http.MethodGet, "/api/teams", nil, &v)
}

// Team shows one team; empty means the only one.
func (c *Client) Team(ctx context.Context, team string) (core.TeamView, error) {
	var v core.TeamView
	return v, c.do(ctx, http.MethodGet, teamPath(team), nil, &v)
}

// TeamDeps is a team's dependencies on other teams (spec 19.8).
func (c *Client) TeamDeps(ctx context.Context, team string) (core.DepsView, error) {
	var v core.DepsView
	return v, c.do(ctx, http.MethodGet, teamPath(team)+"/deps", nil, &v)
}

// CreateTeam creates a team.
func (c *Client) CreateTeam(ctx context.Context, name string) (core.TeamView, error) {
	var v core.TeamView
	return v, c.do(ctx, http.MethodPost, "/api/teams", TeamRequest{Name: name}, &v)
}

// Invite makes an invite token.
func (c *Client) Invite(ctx context.Context, team, email, expires string) (core.InviteResult, error) {
	var v core.InviteResult
	return v, c.do(ctx, http.MethodPost, teamPath(team)+"/invites", TeamRequest{Email: email, Expires: expires}, &v)
}

// RemovalPreview lists the documents a removal reassigns.
func (c *Client) RemovalPreview(ctx context.Context, team, email string) ([]core.Reassigned, error) {
	var v []core.Reassigned
	return v, c.do(ctx, http.MethodGet, teamPath(team)+"/removal?email="+url.QueryEscape(email), nil, &v)
}

// Remove removes a member.
func (c *Client) Remove(ctx context.Context, team, email string) (core.TeamView, error) {
	var v core.TeamView
	return v, c.do(ctx, http.MethodPost, teamPath(team)+"/remove", TeamRequest{Email: email}, &v)
}

// SetOwner adds or removes an owner.
func (c *Client) SetOwner(ctx context.Context, team, email string, owner bool) (core.TeamView, error) {
	var v core.TeamView
	return v, c.do(ctx, http.MethodPost, teamPath(team)+"/owners", TeamRequest{Email: email, Owner: &owner}, &v)
}

// Replicate runs a replication round now.
func (c *Client) Replicate(ctx context.Context, team string) (core.TeamStatus, error) {
	var v core.TeamStatus
	return v, c.do(ctx, http.MethodPost, teamPath(team)+"/replicate", struct{}{}, &v)
}

// scopeQuery is ?team= for a list (spec 13); empty for everything.
func scopeQuery(team string) string {
	if team == "" {
		return ""
	}
	return "?team=" + url.QueryEscape(team)
}

// Seeds lists the seeds of a scope.
func (c *Client) Seeds(ctx context.Context, team string) ([]core.SeedView, error) {
	var v []core.SeedView
	return v, c.do(ctx, http.MethodGet, "/api/seeds"+scopeQuery(team), nil, &v)
}

// Waiting lists the waiting items of a scope (spec 11.3).
func (c *Client) Waiting(ctx context.Context, team string) ([]core.WaitingItem, error) {
	var v []core.WaitingItem
	return v, c.do(ctx, http.MethodGet, "/api/waiting"+scopeQuery(team), nil, &v)
}

// MarkSeen clears the handed-to-you item of a document; it reports
// whether there was one.
func (c *Client) MarkSeen(ctx context.Context, path string) (bool, error) {
	var v struct {
		Cleared bool `json:"cleared"`
	}
	err := c.do(ctx, http.MethodPost, "/api/waiting/seen", map[string]string{"path": path}, &v)
	return v.Cleared, err
}

// CancelInvite cancels an open invite.
func (c *Client) CancelInvite(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/invites/"+url.PathEscape(id), nil, nil)
}

// Promote turns a seed into a blueprint (spec 6.11).
func (c *Client) Promote(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, "/api/promote", map[string]string{"path": path}, nil)
}
