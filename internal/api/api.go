// Package api answers the requests of kalka's page about a node's
// documents (spec 13): what a page over a project folder asks for, and
// the part of the daemon's API that only reads. It needs no port, no lock
// and no network, so the same code answers inside a browser.
package api

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/golbinski/kalka/internal/core"
)

// WriteJSON answers with v.
func WriteJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

// Problem is the body of a failed request.
type Problem struct {
	Error string `json:"error"`
	Kind  string `json:"kind,omitempty"`
	// Fields: messages per field of a plugin's settings (spec 10.6).
	Fields map[string]string `json:"fields,omitempty"`
}

// Fail answers with an error and its kind (spec 12.3).
func Fail(w http.ResponseWriter, code int, err error) {
	WriteJSON(w, code, Problem{Error: err.Error(), Kind: core.KindOf(err), Fields: core.FieldsOf(err)})
}

// Get answers a GET with what f returns; an error has the status code.
func Get(code int, f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		v, err := f(r)
		if err != nil {
			Fail(w, code, err)
			return
		}
		WriteJSON(w, http.StatusOK, v)
	}
}

// List answers a GET with the list of a scope, read from ?team= (spec
// 13).
func List(n *core.Node, f func(core.Scope) any) http.HandlerFunc {
	return Get(http.StatusBadRequest, func(r *http.Request) (any, error) {
		sc, err := n.ResolveScope(r.URL.Query().Get("team"))
		if err != nil {
			return nil, err
		}
		return f(sc), nil
	})
}

// ReadBody decodes the JSON body of a request.
func ReadBody(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return fmt.Errorf("bad request body: %w", err)
	}
	return nil
}
