// Package ghcli asks GitHub through the user's own `gh` login; kalka keeps
// no token of its own.
package ghcli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

// CLI calls `gh api` without a shell; the endpoint is built only from
// validated parts and always starts with "repos/".
type CLI struct{ Host string }

// Get returns the HTTP status and body; accept "" means JSON.
func (g CLI) Get(endpoint, accept string) (int, []byte, error) {
	args := []string{"api", "--include", "--method", "GET"}
	if g.Host != "" {
		args = append(args, "--hostname", g.Host)
	}
	if accept != "" {
		args = append(args, "-H", "Accept: "+accept)
	}
	args = append(args, endpoint)
	cmd := exec.Command("gh", args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		if errors.Is(err, exec.ErrNotFound) {
			return 0, nil, errors.New("the gh CLI is not installed: install it and run gh auth login")
		}
		return 0, nil, err
	}
	status, body, ok := splitResponse(out.Bytes())
	if !ok {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = "no response"
		}
		if strings.Contains(msg, "auth login") {
			msg = "gh is not logged in: run gh auth login"
		}
		return 0, nil, errors.New("gh: " + msg)
	}
	return status, body, nil
}

// splitResponse reads `gh api --include` output: a status line, headers,
// a blank line, the body.
func splitResponse(b []byte) (int, []byte, bool) {
	b = bytes.TrimLeft(b, "\r\n")
	line, rest, _ := bytes.Cut(b, []byte("\n"))
	f := strings.Fields(string(line))
	if len(f) < 2 || !strings.HasPrefix(f[0], "HTTP/") {
		return 0, nil, false
	}
	status, err := strconv.Atoi(f[1])
	if err != nil {
		return 0, nil, false
	}
	for {
		l, r, found := bytes.Cut(rest, []byte("\n"))
		if len(bytes.TrimSpace(l)) == 0 || !found {
			if !found {
				r = nil
			}
			return status, r, true
		}
		rest = r
	}
}

// State is what gh says about its login.
type State int

const (
	Missing State = iota
	LoggedOut
	LoggedIn
)

// Login asks gh whether it is logged in to github.com: offline with
// `gh auth token` (the token is discarded), or, with check, against
// GitHub with `gh auth status`.
func Login(check bool) State {
	args := []string{"auth", "token", "--hostname", "github.com"}
	if check {
		args = []string{"auth", "status", "--hostname", "github.com"}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gh", args...)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "NO_COLOR=1")
	cmd.Stdout, cmd.Stderr = io.Discard, io.Discard
	err := cmd.Run()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return LoggedIn
	case errors.As(err, &exitErr):
		return LoggedOut
	default:
		return Missing
	}
}
