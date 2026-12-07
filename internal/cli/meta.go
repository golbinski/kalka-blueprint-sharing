package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/name"
)

// strList is a flag given several times.
type strList []string

func (l *strList) String() string     { return strings.Join(*l, ",") }
func (l *strList) Set(s string) error { *l = append(*l, s); return nil }

// setFlags lists the flags given on the command line.
func setFlags(fs *flag.FlagSet) map[string]bool {
	out := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { out[f.Name] = true })
	return out
}

// cmdMeta is `kalka meta <file> [--parent <id|pin>]… [--no-parent]
// [--issue <ref>] [--reference <v>] [--undo] [--json]` (spec 6.20): the
// kalka_ keys are set through kalka. A team document's change is released
// at once, by its owner; a Personal document is written. --undo restores
// keys edited by hand to their released values.
func cmdMeta(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("meta", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	var parents strList
	fs.Var(&parents, "parent", "a parent's kalka_id or a domain pin <team>/<domain>@v<N>; repeat for several")
	noParent := fs.Bool("no-parent", false, "remove kalka_parent")
	issue := fs.String("issue", "", "the issue reference <scheme>:<id>; empty removes it")
	ref := fs.String("reference", "", "the blueprint reference version, kalka-blueprint@v<N>; empty removes it")
	undo := fs.Bool("undo", false, "restore the kalka_ keys edited by hand to their released values")
	use := func() int {
		fmt.Fprintf(stderr, "usage: %s meta <file> [--parent <id|pin>]… [--no-parent] [--issue <ref>] [--reference <v>] [--json]\n       %s meta <file> --undo [--json]\n", name.Binary, name.Binary)
		return exitUsage
	}
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) != 1 {
		return use()
	}
	set := setFlags(fs)
	var m core.Meta
	if len(parents) > 0 || *noParent {
		if len(parents) > 0 && *noParent {
			return use()
		}
		m.Parents, m.SetParent = parents, true
	}
	if set["issue"] {
		m.Issue = issue
	}
	if set["reference"] {
		m.Reference = ref
	}
	if *undo == (m.SetParent || m.Issue != nil || m.Reference != nil) {
		return use()
	}
	c, code := daemonFor(*asJSON, stdout, stderr)
	if c == nil {
		return code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := c.Meta(ctx, absPath(pos[0]), m, *undo)
	if err != nil {
		return failWith(*asJSON, stdout, stderr, err)
	}
	if *asJSON {
		writeJSON(stdout, r)
		return exitOK
	}
	switch {
	case len(r.Keys) == 0:
		fmt.Fprintln(stdout, "nothing changed")
	case *undo:
		fmt.Fprintf(stdout, "restored %s\n", strings.Join(r.Keys, ", "))
	case r.Version > 0:
		fmt.Fprintf(stdout, "changed %s, released as version %d\n", strings.Join(r.Keys, ", "), r.Version)
	default:
		fmt.Fprintf(stdout, "changed %s\n", strings.Join(r.Keys, ", "))
	}
	return exitOK
}

// cmdTrack is `kalka track <file> [--as blueprint|domain] [--name
// <domain>] [--parent <id|pin>]…`: a Personal note gets its kind and
// parents (spec 6.20).
func cmdTrack(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("track", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	kind := fs.String("as", "blueprint", "blueprint or domain")
	domain := fs.String("name", "", "a domain draft's name")
	var parents strList
	fs.Var(&parents, "parent", "a parent's kalka_id or a domain pin <team>/<domain>@v<N>; repeat for several")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) != 1 {
		fmt.Fprintf(stderr, "usage: %s track <file> [--as blueprint|domain] [--name <domain>] [--parent <id|pin>]… [--json]\n", name.Binary)
		return exitUsage
	}
	c, code := daemonFor(*asJSON, stdout, stderr)
	if c == nil {
		return code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := c.Track(ctx, absPath(pos[0]), *kind, *domain, parents)
	if err != nil {
		return failWith(*asJSON, stdout, stderr, err)
	}
	if *asJSON {
		writeJSON(stdout, r)
		return exitOK
	}
	fmt.Fprintf(stdout, "%s is tracked as a %s draft\n", pos[0], *kind)
	return exitOK
}
