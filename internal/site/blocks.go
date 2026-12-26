package site

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/golbinski/kalka/internal/blueprint"
)

// Block is a fenced block of a page.
type Block struct {
	Lang string
	Body string
	// First and Last are the lines of the fences, from 0.
	First, Last int
	// File is the .md file that the paragraph above names last, as code,
	// "" when it names none.
	File string
}

var (
	fenceLine = regexp.MustCompile("^(`{3,}|~{3,})[ \t]*([a-z]*)[ \t]*$")
	named     = regexp.MustCompile("`([A-Za-z0-9._/@-]+\\.md)`")
	typed     = regexp.MustCompile("(?m)^`{3,}(?:" + strings.Join(blueprint.Kinds, "|") + ")[ \t]*$")
)

// Blocks are the fenced blocks of a page that start in its first column.
func Blocks(text string) []Block {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	var out []Block
	for i := 0; i < len(lines); i++ {
		m := fenceLine.FindStringSubmatch(lines[i])
		if m == nil {
			continue
		}
		b := Block{Lang: m[2], First: i}
		for i++; i < len(lines) && !(strings.HasPrefix(lines[i], m[1]) && strings.Trim(lines[i], m[1][:1]+" ") == ""); i++ {
			b.Body += lines[i] + "\n"
		}
		b.Last = i
		// The paragraph above, with one blank line between.
		j := b.First - 1
		if j >= 0 && lines[j] == "" {
			j--
		}
		var above string
		for ; j >= 0 && lines[j] != ""; j-- {
			above = lines[j] + "\n" + above
		}
		if n := named.FindAllStringSubmatch(above, -1); n != nil {
			b.File = n[len(n)-1][1]
		}
		out = append(out, b)
	}
	return out
}

// Live reports whether a block is an example that the site checks and
// draws: a document with a typed block.
func (b Block) Live() bool { return b.Lang == "markdown" && typed.MatchString(b.Body) }

// Name is the file a document block is shown as.
func (b Block) Name() string {
	if b.File == "" {
		return "example.md"
	}
	return b.File
}

// Command is one command of a console block and what the page says it
// prints.
type Command struct {
	Line   string
	Prints string
}

// Commands are the commands of a console block: the lines that start with
// "$ ", each with the lines below it.
func (b Block) Commands() ([]Command, error) {
	var out []Command
	for _, l := range strings.SplitAfter(b.Body, "\n") {
		if c, ok := strings.CutPrefix(l, "$ "); ok {
			out = append(out, Command{Line: strings.TrimSpace(c)})
		} else if len(out) > 0 {
			out[len(out)-1].Prints += l
		} else if l != "" {
			return nil, fmt.Errorf("a console block starts with a command, not %q", l)
		}
	}
	return out, nil
}

// Same reports whether a command printed what the page says. A line with
// only … stands for any lines.
func Same(says, printed string) bool {
	parts := strings.Split("\n"+strings.TrimRight(says, "\n")+"\n", "\n…\n")
	rest := "\n" + strings.TrimRight(printed, "\n") + "\n"
	for i, p := range parts {
		if i > 0 {
			p = "\n" + p
		}
		if i < len(parts)-1 {
			p += "\n"
		}
		at := strings.Index(rest, p)
		if i == len(parts)-1 && i > 0 {
			at = strings.LastIndex(rest, p)
		}
		if at < 0 || i == 0 && at != 0 {
			return false
		}
		rest = rest[at+len(p):]
		if i < len(parts)-1 {
			rest = "\n" + rest
		}
	}
	return rest == ""
}

// Patch applies a diff block to a document: lines that start with a space
// or "-" are there one after the other, once, and "+" adds one.
func Patch(text, diff string) (string, error) {
	var old, now string
	for _, l := range strings.SplitAfter(diff, "\n") {
		if l == "" {
			continue
		}
		switch l[0] {
		case ' ':
			old, now = old+l[1:], now+l[1:]
		case '\n':
			old, now = old+l, now+l
		case '-':
			old += l[1:]
		case '+':
			now += l[1:]
		default:
			return "", fmt.Errorf("%q starts with no space, + or -", l)
		}
	}
	if n := strings.Count("\n"+text, "\n"+old); n != 1 {
		return "", fmt.Errorf("the lines of the diff are there %d times", n)
	}
	return strings.Replace("\n"+text, "\n"+old, "\n"+now, 1)[1:], nil
}
