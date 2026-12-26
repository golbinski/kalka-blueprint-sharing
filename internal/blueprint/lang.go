package blueprint

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/golbinski/kalka/internal/rules"
)

// The kalka language (docs/language.md): one line-oriented syntax for
// every typed block. A block is header lines in column 0 (an item
// `<keyword> <name>: <text>`, a section `<keyword> <text>`, or a
// declaration `<keyword> <ref>`) and attribute lines indented by two
// spaces (`<keyword> <value>`). One line is one value; a list is a
// repeated keyword. The lexical rules are the S group, shared by all
// blocks; each block's own rules come after.

// Types of a keyword's value.
type kwType int

const (
	kwText  kwType = iota // free text: colons and commas are ordinary
	kwRef                 // one reference, no spaces
	kwLabel               // a reference with an optional ": label"
	kwTerm                // the name of a term, which may hold spaces
	kwEnum                // one of a fixed set of words
	kwCond                // a condition: an id with an optional ": text"
)

// keyword is one row of the keyword table.
type keyword struct {
	name   string
	typ    kwType
	many   bool
	values []string // for kwEnum
}

// headerKind is what a column-0 keyword starts.
type headerKind int

const (
	hdrItem    headerKind = iota // <keyword> <name>: <text>, with attributes
	hdrSection                   // <keyword> <text>, no attributes
	hdrDecl                      // <keyword> <ref>, no attributes
)

// header is a column-0 keyword of one block.
type header struct {
	name string
	kind headerKind
	// spaced: the item's name may hold spaces and ends at the first ": "
	// (term); otherwise it is an id.
	spaced bool
	attrs  []keyword
	// declTyp is a declaration's value type.
	declTyp kwType
}

// blockLang is one block's part of the keyword table.
type blockLang struct {
	info    string
	headers []header
}

func (l *blockLang) header(name string) *header {
	for i := range l.headers {
		if l.headers[i].name == name {
			return &l.headers[i]
		}
	}
	return nil
}

func (l *blockLang) attrNames() []string {
	var out []string
	for _, h := range l.headers {
		for _, a := range h.attrs {
			if !slices.Contains(out, a.name) {
				out = append(out, a.name)
			}
		}
	}
	return out
}

func (l *blockLang) headerNames() []string {
	var out []string
	for _, h := range l.headers {
		out = append(out, h.name)
	}
	return out
}

func (h *header) attr(name string) *keyword {
	for i := range h.attrs {
		if h.attrs[i].name == name {
			return &h.attrs[i]
		}
	}
	return nil
}

// The keyword table (docs/language.md, 3).
var (
	glossaryLang = &blockLang{info: GlossaryInfo, headers: []header{
		{name: "term", kind: hdrItem, spaced: true, attrs: []keyword{
			{name: "form", typ: kwText, many: true},
			{name: "alias", typ: kwText, many: true},
			{name: "see", typ: kwTerm, many: true},
		}},
		{name: "for", kind: hdrDecl, declTyp: kwRef},
		{name: "retires", kind: hdrDecl, declTyp: kwTerm},
	}}
	invariantsLang = &blockLang{info: InvariantsInfo, headers: []header{
		{name: "invariant", kind: hdrItem, attrs: []keyword{
			{name: "why", typ: kwText},
		}},
		{name: "for", kind: hdrDecl, declTyp: kwRef},
		{name: "retires", kind: hdrDecl, declTyp: kwRef},
	}}
	goalsLang = &blockLang{info: GoalsInfo, headers: []header{
		{name: "goal", kind: hdrItem, attrs: []keyword{
			{name: "realizes", typ: kwRef, many: true},
		}},
	}}
	traceLang = &blockLang{info: TraceInfo, headers: []header{
		{name: "lane", kind: hdrSection},
		{name: "step", kind: hdrItem, attrs: []keyword{
			{name: "next", typ: kwLabel, many: true},
			{name: "back", typ: kwLabel, many: true},
			{name: "realizes", typ: kwRef, many: true},
			{name: "ref", typ: kwRef},
			{name: "guards", typ: kwRef, many: true},
			{name: "requires", typ: kwCond, many: true},
			{name: "ensures", typ: kwCond, many: true},
			{name: "ends", typ: kwCond, many: true},
			{name: "changes", typ: kwTerm, many: true},
			{name: "why", typ: kwText},
			{name: "change", typ: kwEnum, values: []string{ChangeNew, ChangeModified, ChangeRemoved}},
		}},
	}}
	walkthroughLang = &blockLang{info: WalkthroughInfo, headers: []header{
		{name: "stop", kind: hdrItem, attrs: []keyword{
			{name: "says", typ: kwText},
			{name: "shows", typ: kwRef, many: true},
			{name: "how", typ: kwText},
			{name: "without", typ: kwRef, many: true},
		}},
	}}
)

// langAttr is one attribute line.
type langAttr struct {
	Keyword string
	Value   string // the reference, or the text
	Label   string // after ": " in a labelled reference or a condition
	Line    int
}

// langItem is a header line with its attributes. For a section and a
// declaration, Text is the value and there are no attributes.
type langItem struct {
	Keyword string
	Name    string
	Text    string
	Line    int
	// Section is the text of the section header above it (a trace's lane),
	// "" before any.
	Section string
	Attrs   []langAttr
}

func (it *langItem) all(kw string) []langAttr {
	var out []langAttr
	for _, a := range it.Attrs {
		if a.Keyword == kw {
			out = append(out, a)
		}
	}
	return out
}

func (it *langItem) one(kw string) string {
	for _, a := range it.Attrs {
		if a.Keyword == kw {
			return a.Value
		}
	}
	return ""
}

// lines is the line of each value of kw, the first when one repeats.
func (it *langItem) lines(kw string) map[string]int {
	out := map[string]int{}
	for _, a := range it.Attrs {
		if _, ok := out[a.Value]; a.Keyword == kw && !ok {
			out[a.Value] = a.Line
		}
	}
	return out
}

func (it *langItem) values(kw string) []string {
	var out []string
	for _, a := range it.Attrs {
		if a.Keyword == kw {
			out = append(out, a.Value)
		}
	}
	return out
}

var (
	langIDRe     = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
	keywordishRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*:?$`)
)

// langParser reads one block; lines are file lines.
type langParser struct {
	lang   *blockLang
	base   int    // file line of the opening fence
	node   string // the domain node a for line above names
	errors []TraceError
	warns  []TraceError
}

func (p *langParser) fail(rule, node string, line int, format string, a ...any) {
	p.errors = append(p.errors, newTraceError(rule, node, line, fmt.Sprintf(format, a...)))
}

// twice reports an item whose name another block's item has. As with a line
// that is not read, a proposal with one is refused.
func (p *langParser) twice(name string, line, first int) {
	e := newTraceError(rules.NameUsedTwice, name, line, nameTwice(name, first))
	e.Traits = rules.Lexical
	p.errors = append(p.errors, e)
}

func (p *langParser) warn(rule, node string, line int, format string, a ...any) {
	p.warns = append(p.warns, newTraceError(rule, node, line, fmt.Sprintf(format, a...)))
}

// fix records an error with a suggested replacement of the whole line.
// fix reports an error whose fix replaces the whole line with repl. A line
// gets one fix: each repl is built on the line as the fixes before it left
// it, so the last one carries them all, over the span of the line as
// written, and the earlier ones lose theirs.
func (p *langParser) fix(rule string, line int, raw, repl string, format string, a ...any) {
	f := &Fix{Text: repl, Line: line, Column: 1, EndLine: line, EndColumn: utf8.RuneCountInString(raw) + 1}
	for i := len(p.errors) - 1; i >= 0 && p.errors[i].Line == line; i-- {
		if prev := p.errors[i].Fix; prev != nil {
			f.EndColumn = prev.EndColumn
			p.errors[i].Fix = nil
		}
	}
	e := newTraceError(rule, "", line, fmt.Sprintf(format, a...))
	e.Fix = f
	p.errors = append(p.errors, e)
}

// fence checks the opening fence: it names the block and nothing else
// (word-after-kind). A word after the kind is a warning with a fix that removes it;
// the block is read all the same.
func (p *langParser) fence(info, raw string) {
	words := strings.Fields(info)
	if len(words) < 2 {
		return
	}
	name := p.lang.info
	msg := fmt.Sprintf("a fence names only its block; write ```%s", name)
	w := newTraceError(rules.WordAfterKind, "", p.base, msg)
	if i := strings.Index(raw, info); i >= 0 {
		k := i + strings.Index(info, words[0]) + len(words[0])
		w.Fix = &Fix{Text: raw[:k], Line: p.base, Column: 1, EndLine: p.base, EndColumn: utf8.RuneCountInString(raw) + 1}
	}
	p.warns = append(p.warns, w)
}

// gherkin are the words of familiar formats a writer may reach for, with
// what the kalka language writes instead.
var driftWords = map[string]string{
	"scenario":   "goal G1: <what is true when it is done>",
	"feature":    "a heading in the prose, and goal G1: <the outcome>",
	"background": "a sentence in the prose above the block",
	"examples":   "one goal per case",
	"rule":       "invariant I1: <what must hold>",
	"lanes":      "lane business, then lane code, each a line of its own",
	"nodes":      "step B1: <what happens>, under its lane",
	"invariants": "invariant I1: <what must hold>",
	"goals":      "goal G1: <the outcome>",
}

// parse lexes src. Lines that do not lex are reported and skipped; the
// items that do are returned in order.
func (p *langParser) parse(src string) []langItem {
	var out []langItem
	var cur *langItem  // the item attributes attach to
	var curHdr *header // its header
	skipping := false  // attributes of an ignored or broken header
	section := ""
	// The text value a line indented by four spaces continues: the item's
	// text (attr -1) or its attribute attr; item -1 when there is none.
	contItem, contAttr := -1, -1
	lines := strings.Split(strings.TrimSuffix(src, "\n"), "\n")
lines:
	for i, raw := range lines {
		line := p.base + 1 + i
		raw = strings.TrimSuffix(raw, "\r")
		l := strings.TrimRight(raw, " ")
		if strings.TrimSpace(l) == "" {
			contItem = -1
			continue
		}
		if strings.Contains(l, "\t") {
			repl := strings.ReplaceAll(l, "\t", "  ")
			p.fix(rules.TabInBlock, line, l, repl, "a tab; indent with two spaces and separate words with spaces")
			l = repl
		}
		indent := len(l) - len(strings.TrimLeft(l, " "))
		body := l[indent:]
		if strings.HasPrefix(body, "#") || strings.HasPrefix(body, "//") {
			p.fail(rules.CommentInBlock, "", line, "a block has no comments; say it in the prose around the block")
			continue
		}
		if strings.HasPrefix(body, "- ") || body == "-" {
			p.drift(line, l, "a YAML list item; the kalka language has no dashes: write a header line such as %s with its attributes indented below it", p.example())
			if indent == 0 {
				cur, curHdr, skipping = nil, nil, true
			}
			continue
		}
		if indent == 4 {
			if contItem < 0 {
				p.fail(rules.WrongIndentation, "", line, "indented by 4 spaces, which continues the text of the line above; there is no text above to continue (a header starts in column 0, its attributes are indented by two)")
				continue
			}
			it := &out[contItem]
			if contAttr < 0 {
				it.Text += " " + body
			} else {
				it.Attrs[contAttr].Value += " " + body
			}
			continue
		}
		contItem = -1
		word, rest, _ := strings.Cut(body, " ")
		colon := strings.HasSuffix(word, ":")
		kw := strings.TrimSuffix(word, ":")
		lower := strings.ToLower(kw)
		switch indent {
		case 0:
			if p.gherkin(line, l, kw, rest, cur) {
				cur, curHdr, skipping = nil, nil, true
				continue
			}
			if d, ok := driftWords[lower]; ok && p.lang.header(kw) == nil && (colon || kw != lower || strings.TrimSpace(rest) == "") {
				p.drift(line, l, "%s is YAML; in the kalka language write %s", kw, d)
				cur, curHdr, skipping = nil, nil, true
				continue
			}
			if strings.HasPrefix(lower, "x-") {
				cur, curHdr, skipping = nil, nil, true
				continue
			}
			h := p.lang.header(kw)
			if h == nil && kw != lower && p.lang.header(lower) != nil {
				p.fix(rules.KeywordNotLowercase, line, l, lower+l[len(kw):], "keywords are lower case; write %s", lower)
				h = p.lang.header(lower)
				kw = lower
			}
			if h == nil {
				if p.lang.header(lower) == nil {
					for _, hh := range p.lang.headers {
						if hh.attr(lower) != nil {
							p.fail(rules.KeywordMisplaced, "", line, "%s is an attribute; indent it by two spaces under the %s it belongs to", lower, hh.name)
							cur, curHdr, skipping = nil, nil, true
							continue lines
						}
					}
				}
				p.unknown(line, kw, p.lang.headerNames())
				cur, curHdr, skipping = nil, nil, true
				continue
			}
			if colon {
				p.fix(rules.ColonAfterKeyword, line, l, strings.Replace(l, word, kw, 1), "no colon after the keyword %s; write %s %s", kw, kw, strings.TrimSpace(rest))
			}
			it, ok := p.headerLine(h, line, strings.TrimSpace(rest))
			skipping = !ok
			cur, curHdr = nil, nil
			if !ok {
				continue
			}
			if h.kind == hdrSection {
				section = it.Text
			}
			it.Section = section
			out = append(out, it)
			if h.kind == hdrItem {
				cur, curHdr = &out[len(out)-1], h
				contItem, contAttr = len(out)-1, -1
			}
		case 2:
			if p.gherkin(line, l, kw, rest, cur) {
				continue
			}
			if strings.HasPrefix(lower, "x-") {
				continue
			}
			if skipping {
				continue
			}
			if cur == nil {
				p.fail(rules.AttributeWithoutItem, "", line, "an attribute with no item above it; attributes are indented under a header line such as %s", p.example())
				continue
			}
			a := curHdr.attr(kw)
			if a == nil && kw != lower && curHdr.attr(lower) != nil {
				p.fix(rules.KeywordNotLowercase, line, l, "  "+lower+l[2+len(kw):], "keywords are lower case; write %s", lower)
				a, kw = curHdr.attr(lower), lower
			}
			if a == nil {
				if p.lang.header(lower) != nil {
					p.fail(rules.KeywordMisplaced, "", line, "%s starts a line of its own; write it in column 0, not indented", lower)
					continue
				}
				var known []string
				for _, k := range curHdr.attrs {
					known = append(known, k.name)
				}
				p.unknown(line, kw, known)
				continue
			}
			if colon {
				p.fix(rules.ColonAfterKeyword, line, l, strings.Replace(l, word, kw, 1), "no colon after the keyword %s; write %s %s", kw, kw, strings.TrimSpace(rest))
			}
			n := len(cur.Attrs)
			p.attrLine(cur, a, line, strings.TrimSpace(rest))
			if a.typ == kwText && len(cur.Attrs) > n {
				contItem, contAttr = len(out)-1, n
			}
		default:
			p.fail(rules.WrongIndentation, "", line, "indented by %d spaces; a header starts in column 0, its attributes are indented by exactly two, and four spaces continue the text above", indent)
		}
	}
	return out
}

// example is a header line of the block, for messages.
func (p *langParser) example() string {
	switch p.lang.info {
	case GlossaryInfo:
		return "term copy: <definition>"
	case InvariantsInfo:
		return "invariant I1: <what must hold>"
	case GoalsInfo:
		return "goal G1: <the outcome>"
	case WalkthroughInfo:
		return "stop W1: <what happens>"
	}
	return "step B1: <what happens>"
}

func (p *langParser) drift(line int, raw, format string, a ...any) {
	p.errors = append(p.errors, newTraceError(rules.ForeignFormat, "", line, fmt.Sprintf(format, a...)))
	_ = raw
}

// gherkin reports Gherkin's steps and its and/but, in any case and at any
// indentation; it returns true when the line was one of them. A goals
// block says the outcome; the steps belong to the test.
func (p *langParser) gherkin(line int, raw, kw, rest string, cur *langItem) bool {
	switch strings.ToLower(kw) {
	case "given", "when", "then", "and", "but":
		p.drift(line, raw, "%s is Gherkin; say the outcome as a goal, goal G5: <what is true when it is done>, one goal per case, and leave the steps to the test", kw)
		return true
	}
	return false
}

// unknown warns about a keyword that is not in the table (unknown-keyword).
func (p *langParser) unknown(line int, kw string, known []string) {
	if !keywordishRe.MatchString(kw) {
		p.warn(rules.UnknownKeyword, "", line, "%q does not start with a keyword, so the line is ignored; a line starts with one of %s", kw, strings.Join(known, ", "))
		return
	}
	msg := fmt.Sprintf("unknown keyword %s is ignored", kw)
	if s := nearest(kw, known); s != "" {
		msg += fmt.Sprintf("; did you mean %s?", s)
	} else {
		msg += fmt.Sprintf("; the keywords here are %s, and one of your own starts with x-", strings.Join(known, ", "))
	}
	p.warn(rules.UnknownKeyword, "", line, "%s", msg)
}

// plainly ends the message of an item named as a reference, library#L1:
// the name to write, and the node a for line has already said.
func (p *langParser) plainly(keyword, name string) string {
	name = strings.TrimSpace(name[strings.LastIndex(name, "#")+1:])
	if name == "" {
		return ""
	}
	msg := fmt.Sprintf(": write %s %s", keyword, name)
	if p.node != "" {
		msg += "; the block is already for " + p.node
	}
	return msg
}

// headerLine reads what follows a header keyword.
func (p *langParser) headerLine(h *header, line int, rest string) (langItem, bool) {
	it := langItem{Keyword: h.name, Line: line}
	switch h.kind {
	case hdrSection:
		if rest == "" {
			p.fail(rules.HeaderIncomplete, "", line, "%s needs a name: %s business", h.name, h.name)
			return it, false
		}
		it.Text = rest
		return it, true
	case hdrDecl:
		if rest == "" {
			p.fail(rules.ValueMissing, "", line, "%s needs a value: %s <name>", h.name, h.name)
			return it, false
		}
		if h.declTyp != kwTerm && strings.ContainsAny(rest, " ") {
			p.fail(rules.ReferenceWithSpaces, "", line, "%s names one name with no spaces, such as %s %s; write one per line", h.name, h.name, strings.Fields(rest)[0])
			return it, false
		}
		if h.name == "for" {
			p.node = rest
		}
		it.Text = rest
		return it, true
	}
	name, text, ok := strings.Cut(rest, ": ")
	if !ok && strings.HasSuffix(rest, ":") {
		name, text, ok = strings.TrimSuffix(rest, ":"), "", true
	}
	name, text = strings.TrimSpace(name), strings.TrimSpace(text)
	switch {
	case !ok || name == "":
		p.fail(rules.HeaderIncomplete, "", line, "a %s line is %s <name>: <text>, such as %s", h.name, h.name, p.example())
		return it, false
	case strings.Contains(name, "#") && (h.name == "invariant" || h.name == "term"):
		p.fail(rules.NameInvalid, name, line, "%q is written as a reference; an item is named plainly%s", name, p.plainly(h.name, name))
		return it, false
	case !h.spaced && (utf8.RuneCountInString(name) > maxNodeID || !langIDRe.MatchString(name)):
		p.fail(rules.NameInvalid, name, line, "%q is not an id: an id starts with a letter, uses only letters, digits, - and _, and has at most %d characters", name, maxNodeID)
		return it, false
	case text == "":
		p.fail(rules.HeaderIncomplete, name, line, "%s %s has no text after the colon; say it in one line", h.name, name)
		return it, false
	}
	it.Name, it.Text = name, text
	return it, true
}

// attrLine reads one attribute's value into it.
func (p *langParser) attrLine(it *langItem, k *keyword, line int, rest string) {
	if rest == "" {
		p.fail(rules.ValueMissing, it.Name, line, "%s has no value; write %s <value> or remove the line", k.name, k.name)
		return
	}
	if !k.many && slices.ContainsFunc(it.Attrs, func(a langAttr) bool { return a.Keyword == k.name }) {
		p.fail(rules.KeywordRepeated, it.Name, line, "%s is written once per %s; keep one line", k.name, it.Keyword)
		return
	}
	a := langAttr{Keyword: k.name, Value: rest, Line: line}
	switch k.typ {
	case kwRef:
		if strings.Contains(rest, " ") {
			p.fail(rules.ReferenceWithSpaces, it.Name, line, "%s names one reference with no spaces; write one per line, %s %s", k.name, k.name, strings.Fields(rest)[0])
			return
		}
	case kwLabel:
		ref, label, hasLabel := strings.Cut(rest, ": ")
		ref, label = strings.TrimSpace(ref), strings.TrimSpace(label)
		if !hasLabel && strings.HasSuffix(ref, ":") {
			ref, hasLabel = strings.TrimSuffix(ref, ":"), true
		}
		if strings.Contains(ref, " ") || ref == "" {
			p.fail(rules.ReferenceWithSpaces, it.Name, line, "%s names one id with no spaces, optionally followed by \": \" and a label: %s C3: queue empty", k.name, k.name)
			return
		}
		if hasLabel && label == "" {
			p.fail(rules.ValueMissing, it.Name, line, "the label after %s %s is empty; write a label or drop the colon", k.name, ref)
			return
		}
		a.Value, a.Label = ref, label
	case kwCond:
		name, text, hasText := strings.Cut(rest, ": ")
		name, text = strings.TrimSpace(name), strings.TrimSpace(text)
		if !hasText && strings.HasSuffix(name, ":") {
			name, hasText = strings.TrimSuffix(name, ":"), true
		}
		switch {
		case strings.Contains(name, " ") || name == "":
			p.fail(rules.ReferenceWithSpaces, it.Name, line, "%s names one condition with no spaces, followed by \": \" and what holds where it is first named: %s returned: the loan is closed", k.name, k.name)
			return
		case utf8.RuneCountInString(name) > maxNodeID || !langIDRe.MatchString(name):
			p.fail(rules.NameInvalid, it.Name, line, "%s names a condition by an id, not %q: an id starts with a letter, uses only letters, digits, - and _, and has at most %d characters", k.name, name, maxNodeID)
			return
		case hasText && text == "":
			p.fail(rules.ValueMissing, it.Name, line, "the text after %s %s is empty; say what holds or drop the colon", k.name, name)
			return
		}
		a.Value, a.Label = name, text
	case kwEnum:
		if !slices.Contains(k.values, rest) {
			hint := ""
			if k.name == "change" {
				hint = "; a glossary term the step changes goes under changes"
			}
			p.fail(rules.ValueNotAllowed, it.Name, line, "%s is %s, not %q%s", k.name, orList(k.values), rest, hint)
			return
		}
	}
	it.Attrs = append(it.Attrs, a)
}

func orList(vs []string) string {
	if len(vs) < 2 {
		return strings.Join(vs, "")
	}
	return strings.Join(vs[:len(vs)-1], ", ") + " or " + vs[len(vs)-1]
}
