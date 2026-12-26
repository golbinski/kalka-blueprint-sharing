package daemon

import (
	"context"
	"net/http"
	"net/url"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// mountJoins serves joining a team.
func (d *Daemon) mountJoins(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/joins", func(w http.ResponseWriter, _ *http.Request) { api.WriteJSON(w, http.StatusOK, d.Joins()) })
	mux.HandleFunc("POST /api/joins/preview", d.teamCall(func(_ *http.Request, q TeamRequest) (any, error) { return d.JoinPreview(q.Token) }))
	mux.HandleFunc("DELETE /api/joins/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := d.ForgetJoin(r.PathValue("id")); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, map[string]bool{"forgotten": true})
	})
	mux.HandleFunc("POST /api/joins", d.teamCall(func(r *http.Request, q TeamRequest) (any, error) { return d.Join(r.Context(), q.Token) }))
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

// ForgetJoin drops a join by its id or its invite.
func (c *Client) ForgetJoin(ctx context.Context, id string) error {
	return c.do(ctx, http.MethodDelete, "/api/joins/"+url.PathEscape(id), nil, nil)
}

// Joins lists joins.
func (c *Client) Joins(ctx context.Context) ([]core.JoinView, error) {
	var v []core.JoinView
	return v, c.do(ctx, http.MethodGet, "/api/joins", nil, &v)
}
