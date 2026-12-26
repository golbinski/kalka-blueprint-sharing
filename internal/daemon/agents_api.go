package daemon

import (
	"errors"
	"net/http"

	"github.com/golbinski/kalka/internal/agents"
	"github.com/golbinski/kalka/internal/api"
	"github.com/golbinski/kalka/skills"
)

func (d *Daemon) agents() *agents.Agents {
	if d.opts.Agents != nil {
		return d.opts.Agents
	}
	return agents.New(d.dir, d.opts.About.Version)
}

// mountAgents is Settings, Agents (docs/agents.md).
func (d *Daemon) mountAgents(mux *http.ServeMux) {
	answer := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, agents.ErrNotConnected):
			api.Fail(w, http.StatusConflict, err)
		case err != nil:
			api.Fail(w, http.StatusBadGateway, err)
		default:
			api.WriteJSON(w, http.StatusOK, d.agents().State())
		}
	}
	mux.HandleFunc("GET /api/agents", func(w http.ResponseWriter, _ *http.Request) { answer(w, nil) })
	mux.HandleFunc("PUT /api/agents", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Checks *bool `json:"check_after_edit"`
		}
		if err := api.ReadBody(r, &req); err != nil || req.Checks == nil {
			api.Fail(w, http.StatusBadRequest, errors.New("name the setting: {\"check_after_edit\": …}"))
			return
		}
		answer(w, d.agents().SetChecks(*req.Checks))
	})
	for verb, do := range map[string]func(*agents.Agents, agents.Tool) error{
		"connect":    (*agents.Agents).Connect,
		"disconnect": (*agents.Agents).Disconnect,
	} {
		mux.HandleFunc("POST /api/agents/{tool}/"+verb, func(w http.ResponseWriter, r *http.Request) {
			t, ok := agents.ToolByID(r.PathValue("tool"))
			if !ok {
				api.Fail(w, http.StatusNotFound, errors.New("kalka connects claude and copilot"))
				return
			}
			answer(w, do(d.agents(), t))
		})
	}
	// The agent guide (spec 6.13) for *Save a copy*: a download, never
	// written into the folder.
	mux.HandleFunc("GET /api/agents/guide", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/markdown; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+skills.FileName+`"`)
		_, _ = w.Write(skills.Guide())
	})
}
