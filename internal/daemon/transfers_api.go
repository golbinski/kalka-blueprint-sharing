package daemon

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// mountTransfers serves who owns a document: hand-offs, and transfers between teams.
func (d *Daemon) mountTransfers(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/handoff", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path  string `json:"path"`
			Email string `json:"email"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Handoff(q.Path, q.Email)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("POST /api/reassign", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path  string `json:"path"`
			Email string `json:"email"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Reassign(q.Path, q.Email)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	// Transfers between teams (spec 20.7).
	mux.HandleFunc("POST /api/transfers", func(w http.ResponseWriter, r *http.Request) {
		var q TransferRequest
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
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
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
	mux.HandleFunc("GET /api/transfers", api.List(d.Node, func(sc core.Scope) any { return d.TransfersIn(sc) }))
	mux.HandleFunc("POST /api/transfers/{id}/{action}", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Owner string `json:"owner"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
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
			api.Fail(w, http.StatusNotFound, fmt.Errorf("no action %q", r.PathValue("action")))
			return
		}
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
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
