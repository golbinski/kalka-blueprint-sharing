package daemon

import (
	"context"
	"net/http"

	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/internal/core"
)

// mountDomains serves exports to issues (spec 10.5); the lists of domains
// and issues are among api.Reads.
func (d *Daemon) mountDomains(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/export", func(w http.ResponseWriter, r *http.Request) {
		var q struct {
			Path string `json:"path"`
		}
		if err := api.ReadBody(r, &q); err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		res, err := d.Export(r.Context(), q.Path)
		if err != nil {
			api.Fail(w, http.StatusBadRequest, err)
			return
		}
		api.WriteJSON(w, http.StatusOK, res)
	})
}

// Domains lists the domain documents held by the daemon.
func (c *Client) Domains(ctx context.Context, team string) ([]core.DomainRow, error) {
	var v []core.DomainRow
	return v, c.do(ctx, http.MethodGet, "/api/domains"+scopeQuery(team), nil, &v)
}

// Export exports a released blueprint to its issue (spec 10.5).
func (c *Client) Export(ctx context.Context, path string) (core.ExportResult, error) {
	var v core.ExportResult
	return v, c.do(ctx, http.MethodPost, "/api/export", map[string]string{"path": path}, &v)
}
