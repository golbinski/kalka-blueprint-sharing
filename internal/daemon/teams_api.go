package daemon

import (
	"context"
	"fmt"
	"github.com/golbinski/kalka/internal/core"
	"net/http"
	"net/url"
	"time"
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

func (d *Daemon) mountTeams(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/teams", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, d.Teams()) })
	mux.HandleFunc("POST /api/teams", d.teamCall(func(_ *http.Request, q TeamRequest) (any, error) { return d.CreateTeam(q.Name) }))
	mux.HandleFunc("GET /api/teams/{team}", func(w http.ResponseWriter, r *http.Request) {
		v, err := d.Team(teamRef(r))
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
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
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, struct{}{})
	})
	mux.HandleFunc("GET /api/teams/{team}/deps", func(w http.ResponseWriter, r *http.Request) {
		v, err := d.TeamDeps(teamRef(r))
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
	})
	mux.HandleFunc("GET /api/teams/{team}/removal", func(w http.ResponseWriter, r *http.Request) {
		docs, err := d.RemovalPreview(teamRef(r), r.URL.Query().Get("email"))
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, docs)
	})
	mux.HandleFunc("POST /api/teams/{team}/remove", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) { return d.Remove(teamRef(r), q.Email) }))
	mux.HandleFunc("POST /api/teams/{team}/owners", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) {
		return d.SetOwner(teamRef(r), q.Email, q.Owner == nil || *q.Owner)
	}))
	mux.HandleFunc("POST /api/handoff", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path  string `json:"path"`
			Email string `json:"email"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Handoff(q.Path, q.Email)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/reassign", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path  string `json:"path"`
			Email string `json:"email"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Reassign(q.Path, q.Email)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	// Transfers between teams (spec 20.7).
	mux.HandleFunc("POST /api/transfers", func(w http.ResponseWriter, r *http.Request) {
		var q TransferRequest
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		var res core.TransferResult
		var err error
		switch q.Mode {
		case "copy":
			res, err = d.Copy(q.Path, q.Team)
		case "move":
			res, err = d.Move(q.Path, q.Team, q.TakeOver)
		default:
			err = fmt.Errorf("mode %q: copy or move", q.Mode)
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/transfers", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := d.scope(w, r)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, d.TransfersIn(sc))
	})
	mux.HandleFunc("POST /api/transfers/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Owner string `json:"owner"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		id := r.PathValue("id")
		var res any = map[string]string{"id": id}
		var err error
		switch r.PathValue("action") {
		case "accept":
			res, err = d.AcceptTransfer(id, q.Owner)
		case "decline":
			err = d.DeclineTransfer(id)
		case "withdraw":
			err = d.WithdrawTransfer(id)
		default:
			fail(w, http.StatusNotFound, fmt.Errorf("no action %q", r.PathValue("action")))
			return
		}
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/publish", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string         `json:"path"`
			Team string         `json:"team"`
			Note string         `json:"note"`
			As   core.PublishAs `json:"as"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.PublishAs(q.Path, q.Team, q.Note, q.As)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	// The kalka_ keys (spec 6.20): Properties…, Undo, Track.
	mux.HandleFunc("POST /api/meta", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
			Undo bool   `json:"undo"`
			core.Meta
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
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
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	// Adoption (spec 6.21): proposals and the owner's decisions.
	mux.HandleFunc("POST /api/propose", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Domain    string `json:"domain"`
			Text      string `json:"text"`
			Blueprint string `json:"blueprint"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if q.Blueprint != "" {
			lines, err := d.ProposeFrom(q.Blueprint)
			if err != nil {
				fail(w, http.StatusBadRequest, err)
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"proposed": lines})
			return
		}
		path, err := d.ResolveDomain(q.Domain)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Propose(path, q.Text)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/adopt", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			core.AdoptRequest
			Domain string `json:"domain"`
			From   string `json:"from"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		if q.Path == "" {
			path, err := d.ResolveDomain(q.Domain)
			if err != nil {
				fail(w, http.StatusBadRequest, err)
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
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/found", func(w http.ResponseWriter, r *http.Request) {
		var q core.FoundRequest
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Found(q)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/track", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path    string   `json:"path"`
			Kind    string   `json:"kind"`
			Name    string   `json:"name"`
			Parents []string `json:"parents"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Track(q.Path, q.Kind, q.Name, q.Parents)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/release", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path         string   `json:"path"`
			Note         string   `json:"note"`
			Incorporates []string `json:"incorporates"`
			TakeOver     bool     `json:"take_over"` // a team owner becomes the owner first (7.4)
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		release := d.Release
		if q.TakeOver {
			release = d.TakeOverRelease
		}
		res, err := release(q.Path, q.Note, q.Incorporates)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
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
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		approve := d.Approve
		if q.TakeOver {
			approve = d.TakeOverApprove
		}
		res, err := approve(q.Path, q.Note, q.Incorporates)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/domains", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := d.scope(w, r)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, d.DomainsIn(sc))
	})
	mux.HandleFunc("POST /api/delete", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path     string `json:"path"`
			TakeOver bool   `json:"take_over"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		del := d.Delete
		if q.TakeOver {
			del = d.TakeOverDelete
		}
		if err := del(q.Path); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, struct{}{})
	})
	// Issues, export and archive (spec 10.5).
	mux.HandleFunc("GET /api/issues", func(w http.ResponseWriter, r *http.Request) {
		sc, ok := d.scope(w, r)
		if !ok {
			return
		}
		writeJSON(w, http.StatusOK, d.IssuesIn(sc))
	})
	mux.HandleFunc("POST /api/export", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Export(r.Context(), q.Path)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/archive", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path     string `json:"path"`
			Archived bool   `json:"archived"`
			TakeOver bool   `json:"take_over"` // a team owner becomes the owner first (7.4)
		}
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		archive := d.Archive
		if q.TakeOver {
			archive = d.TakeOverArchive
		}
		if err := archive(q.Path, q.Archived); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"archived": q.Archived})
	})
	mux.HandleFunc("POST /api/teams/{team}/replicate", func(w http.ResponseWriter, r *http.Request) {
		team, err := d.TeamHash(teamRef(r))
		if err != nil {
			fail(w, http.StatusNotFound, err)
			return
		}
		st, err := d.ReplicateNow(r.Context(), team)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, st)
	})
	mux.HandleFunc("GET /api/joins", func(w http.ResponseWriter, _ *http.Request) { writeJSON(w, http.StatusOK, d.Joins()) })
	mux.HandleFunc("POST /api/joins/preview", d.teamCall(func(_ *http.Request, q TeamRequest) (any, error) { return d.JoinPreview(q.Token) }))
	mux.HandleFunc("DELETE /api/joins/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := d.ForgetJoin(r.PathValue("id")); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]bool{"forgotten": true})
	})
	mux.HandleFunc("POST /api/joins", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) { return d.Join(r.Context(), q.Token) }))
}

func (d *Daemon) teamCall(f func(*http.Request, TeamRequest) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var q TeamRequest
		if err := readBody(r, &q); err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		v, err := f(r, q)
		if err != nil {
			fail(w, http.StatusBadRequest, err)
			return
		}
		writeJSON(w, http.StatusOK, v)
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

// Handoff makes another member the owner (spec 7.2).
func (c *Client) Handoff(ctx context.Context, path, email string) (core.PublishResult, error) {
	var v core.PublishResult
	return v, c.do(ctx, http.MethodPost, "/api/handoff", map[string]string{"path": path, "email": email}, &v)
}

// Reassign makes any member the owner, for team owners (spec 7.3).
func (c *Client) Reassign(ctx context.Context, path, email string) (core.ReassignResult, error) {
	var v core.ReassignResult
	return v, c.do(ctx, http.MethodPost, "/api/reassign", map[string]string{"path": path, "email": email}, &v)
}

// TransferRequest starts a copy or a move (spec 20.7).
type TransferRequest struct {
	Path     string `json:"path"`
	Team     string `json:"team"`
	Mode     string `json:"mode"`
	TakeOver bool   `json:"take_over,omitempty"`
}

// Transfer starts a copy or a move of path to team.
func (c *Client) Transfer(ctx context.Context, q TransferRequest) (core.TransferResult, error) {
	var v core.TransferResult
	return v, c.do(ctx, http.MethodPost, "/api/transfers", q, &v)
}

// Transfers lists the pending transfers the user may see.
func (c *Client) Transfers(ctx context.Context, team string) ([]core.TransferView, error) {
	var v []core.TransferView
	return v, c.do(ctx, http.MethodGet, "/api/transfers"+scopeQuery(team), nil, &v)
}

// DecideTransfer accepts (owner may be empty), declines or withdraws a
// pending transfer.
func (c *Client) DecideTransfer(ctx context.Context, id, action, owner string) (core.TransferView, error) {
	var v core.TransferView
	return v, c.do(ctx, http.MethodPost, "/api/transfers/"+url.PathEscape(id)+"/"+action, map[string]string{"owner": owner}, &v)
}

// Join redeems a token.
func (c *Client) Join(ctx context.Context, token string) (core.JoinView, error) {
	var v core.JoinView
	return v, c.do(ctx, http.MethodPost, "/api/joins", TeamRequest{Token: token}, &v)
}

// JoinPreview is what the join screen shows for a link or token; it
// never joins.
func (c *Client) JoinPreview(ctx context.Context, token string) (core.JoinPreview, error) {
	var v core.JoinPreview
	return v, c.do(ctx, http.MethodPost, "/api/joins/preview", TeamRequest{Token: token}, &v)
}

// Joins lists joins.
// ForgetJoin drops a join by its id or its invite.
func (c *Client) ForgetJoin(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/joins/"+url.PathEscape(id), nil, nil)
}

func (c *Client) Joins(ctx context.Context) ([]core.JoinView, error) {
	var v []core.JoinView
	return v, c.do(ctx, http.MethodGet, "/api/joins", nil, &v)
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
	if m.Reference != nil {
		body["reference"] = *m.Reference
	}
	return v, c.do(ctx, http.MethodPost, "/api/meta", body, &v)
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

// Domains lists the domain documents held by the daemon.
func (c *Client) Domains(ctx context.Context, team string) ([]core.DomainRow, error) {
	var v []core.DomainRow
	return v, c.do(ctx, http.MethodGet, "/api/domains"+scopeQuery(team), nil, &v)
}

// Delete deletes a published document for the team.
func (c *Client) Delete(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, "/api/delete", map[string]string{"path": path}, nil)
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

// Export exports a released blueprint to its issue (spec 10.5).
func (c *Client) Export(ctx context.Context, path string) (core.ExportResult, error) {
	var v core.ExportResult
	return v, c.do(ctx, http.MethodPost, "/api/export", map[string]string{"path": path}, &v)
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

// Promote turns a seed into a blueprint (spec 6.11).
func (c *Client) Promote(ctx context.Context, path string) error {
	return c.do(ctx, http.MethodPost, "/api/promote", map[string]string{"path": path}, nil)
}
