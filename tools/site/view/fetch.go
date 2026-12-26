//go:build js && wasm

package main

import (
	"context"
	"errors"
	"syscall/js"

	"github.com/golbinski/kalka/internal/github"
)

// fetch is github.Fetch with the browser's own.
func fetch(ctx context.Context, address, accept string, limit int64) (github.Answer, error) {
	headers := map[string]any{}
	if accept != "" {
		headers["Accept"] = accept
	}
	resp, err := await(ctx, js.Global().Call("fetch", address, map[string]any{"headers": headers, "credentials": "omit", "referrerPolicy": "no-referrer"}))
	if err != nil {
		return github.Answer{}, err
	}
	data, err := await(ctx, resp.Call("arrayBuffer"))
	if err != nil {
		return github.Answer{}, err
	}
	raw := js.Global().Get("Uint8Array").New(data)
	body := make([]byte, raw.Length())
	js.CopyBytesToGo(body, raw)
	reset := resp.Get("headers").Call("get", "x-ratelimit-reset")
	at := ""
	if reset.Type() == js.TypeString {
		at = reset.String()
	}
	return github.NewAnswer(resp.Get("status").Int(), body, at, limit)
}

// await is what a Promise comes to.
func await(ctx context.Context, p js.Value) (js.Value, error) {
	type result struct {
		v   js.Value
		err error
	}
	ch := make(chan result, 1)
	var yes, no js.Func
	yes = js.FuncOf(func(_ js.Value, a []js.Value) any {
		v := js.Undefined()
		if len(a) > 0 {
			v = a[0]
		}
		ch <- result{v: v}
		return nil
	})
	no = js.FuncOf(func(_ js.Value, a []js.Value) any {
		ch <- result{err: errors.New("the request got no answer")}
		return nil
	})
	p.Call("then", yes, no)
	select {
	case r := <-ch:
		yes.Release()
		no.Release()
		return r.v, r.err
	case <-ctx.Done():
		// The functions stay: the Promise still calls one of them.
		return js.Undefined(), ctx.Err()
	}
}
