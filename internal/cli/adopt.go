package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/golbinski/kalka/internal/core"
	"github.com/golbinski/kalka/internal/name"
)

// cmdPropose is `kalka propose <domain> [--file <path>] [--json]` (items
// from stdin by default), or `kalka propose --blueprint <file|id>`, which
// writes the missing proposals of an approved blueprint again (spec 6.21).
func cmdPropose(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("propose", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	file := fs.String("file", "", "the items, in invariants and glossary blocks; stdin when absent")
	from := fs.String("blueprint", "", "an approved blueprint whose proposals to write again")
	pos, err := parseInterspersed(fs, args)
	if err != nil || (*from == "") == (len(pos) != 1) {
		fmt.Fprintf(stderr, "usage: %s propose <domain> [--file <path>] [--json]\n       %s propose --blueprint <file> [--json]\n", name.Binary, name.Binary)
		return exitUsage
	}
	var text []byte
	if *from == "" {
		if *file != "" {
			text, err = os.ReadFile(*file)
		} else {
			text, err = io.ReadAll(os.Stdin)
		}
		if err != nil {
			return failWith(*asJSON, stdout, stderr, err)
		}
	}
	c, code := daemonFor(*asJSON, stdout, stderr)
	if c == nil {
		return code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if *from != "" {
		lines, err := c.ProposeBlueprint(ctx, absPath(*from))
		if err != nil {
			return failWith(*asJSON, stdout, stderr, err)
		}
		if *asJSON {
			writeJSON(stdout, map[string]any{"proposed": lines})
			return exitOK
		}
		printProposed(stdout, lines)
		return exitOK
	}
	target := pos[0]
	if _, err := os.Stat(target); err == nil {
		target = absPath(target)
	}
	r, err := c.ProposeDirect(ctx, target, string(text))
	if err != nil {
		return failWith(*asJSON, stdout, stderr, err)
	}
	if *asJSON {
		writeJSON(stdout, r)
		return exitOK
	}
	fmt.Fprintf(stdout, "proposed %d items to %s (%s)\n", r.Items, r.Domain, r.Proposal[:12])
	return exitOK
}

// printProposed prints what approving, or propose --blueprint, proposed.
func printProposed(w io.Writer, lines []core.ProposeLine) {
	for _, l := range lines {
		switch {
		case l.Proposal != "" && l.Re != "":
			fmt.Fprintf(w, "for %s: proposed %d items to %s (%s), superseding %s\n", l.Node, l.Items, l.Domain, l.Proposal[:12], l.Re[:12])
		case l.Proposal != "":
			fmt.Fprintf(w, "for %s: proposed %d items to %s (%s)\n", l.Node, l.Items, l.Domain, l.Proposal[:12])
		default:
			fmt.Fprintf(w, "for %s: not proposed: %s\n", l.Node, l.Skipped)
		}
	}
}

// cmdAdopt is `kalka adopt <domain> <proposal> [--item <name>[=<id>]]…
// [--decline <name>[=<reason>]]… [--all] [--json]`, or `kalka adopt
// <domain> --from <blueprint>`: the domain owner's decision (spec 6.21).
// Items named in neither list are declined; --all adopts every item not
// declined, with the next free ids.
func cmdAdopt(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("adopt", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	all := fs.Bool("all", false, "adopt every item not declined")
	from := fs.String("from", "", "an approved blueprint that was not proposed: propose and decide together")
	var items, declines strList
	fs.Var(&items, "item", "an item to adopt, <name> or <name>=<id>; repeat for several")
	fs.Var(&declines, "decline", "an item to decline, <name> or <name>=<reason>; repeat for several")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) < 1 || len(pos) > 2 || (len(pos) == 2) == (*from != "") {
		fmt.Fprintf(stderr, "usage: %s adopt <domain> <proposal> [--item <name>[=<id>]]… [--decline <name>[=<reason>]]… [--all] [--json]\n       %s adopt <domain> --from <blueprint> [--item …] [--decline …] [--all] [--json]\n", name.Binary, name.Binary)
		return exitUsage
	}
	req := core.AdoptRequest{Adopt: map[string]string{}, Decline: map[string]string{}, All: *all}
	for _, it := range items {
		n, id, _ := strings.Cut(it, "=")
		req.Adopt[n] = id
	}
	for _, it := range declines {
		n, reason, _ := strings.Cut(it, "=")
		req.Decline[n] = reason
	}
	if len(pos) == 2 {
		req.Proposal = pos[1]
	}
	if *from != "" && len(req.Adopt) == 0 {
		req.All = true
	}
	c, code := daemonFor(*asJSON, stdout, stderr)
	if c == nil {
		return code
	}
	target := pos[0]
	if _, err := os.Stat(target); err == nil {
		target = absPath(target)
	}
	fromArg := *from
	if fromArg != "" {
		if _, err := os.Stat(fromArg); err == nil {
			fromArg = absPath(fromArg)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := c.Adopt(ctx, target, req, fromArg)
	if err != nil {
		return failWith(*asJSON, stdout, stderr, err)
	}
	if *asJSON {
		writeJSON(stdout, r)
		return exitOK
	}
	fmt.Fprintf(stdout, "%s (%s)\n", r.Outcome, r.Decision[:12])
	var names []string
	for n := range r.Adopted {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		fmt.Fprintf(stdout, "  adopted %s as %s\n", n, r.Adopted[n])
	}
	for _, n := range r.Declined {
		fmt.Fprintf(stdout, "  declined %s\n", n)
	}
	for _, s := range r.Stale {
		fmt.Fprintf(stdout, "  note: %s\n", s)
	}
	fmt.Fprintln(stdout, "the adopted items are unreleased edits: review them, then release the domain")
	return exitOK
}

// cmdFound is `kalka found <file> <request> [--id <name>=<id>]…` or
// `kalka found <file> <request> --decline [--reason <text>]`: an owner of
// the target team answers a request to found a subdomain (spec 6.21).
// Accepting writes the new domain document into Personal, unpublished.
func cmdFound(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("found", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "print JSON")
	decline := fs.Bool("decline", false, "decline the request")
	reason := fs.String("reason", "", "why it is declined")
	var ids strList
	fs.Var(&ids, "id", "the id a new invariant gets, <name>=<id>; repeat for several")
	pos, err := parseInterspersed(fs, args)
	if err != nil || len(pos) != 2 || (*reason != "" && !*decline) || (*decline && len(ids) > 0) {
		fmt.Fprintf(stderr, "usage: %s found <file> <request> [--id <name>=<id>]… [--json]\n       %s found <file> <request> --decline [--reason <text>] [--json]\n", name.Binary, name.Binary)
		return exitUsage
	}
	req := core.FoundRequest{Path: absPath(pos[0]), Request: pos[1], Decline: *decline, Reason: *reason, IDs: map[string]string{}}
	for _, it := range ids {
		n, id, _ := strings.Cut(it, "=")
		req.IDs[n] = id
	}
	c, code := daemonFor(*asJSON, stdout, stderr)
	if c == nil {
		return code
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	r, err := c.Found(ctx, req)
	if err != nil {
		return failWith(*asJSON, stdout, stderr, err)
	}
	if *asJSON {
		writeJSON(stdout, r)
		return exitOK
	}
	if r.Path == "" {
		fmt.Fprintf(stdout, "declined founding %s/%s\n", r.Team, r.Domain)
		return exitOK
	}
	fmt.Fprintf(stdout, "founded %s/%s: %s, unpublished; add its prose, then publish it to %s\n", r.Team, r.Domain, r.Path, r.Team)
	return exitOK
}
