# The kalka language

This is the business language: what a plan or a domain *says*, in typed blocks, the fenced code blocks whose info string names a kind kalka knows (`goals`, `invariants`, `glossary`, `trace`, `walkthrough`). Everything else is prose, which kalka renders and links but never interprets. This document defines the language every typed block is written in: its lexis, its grammar, the keyword table, references, ids and anchors, one chapter per block, and the knowledge path a document reads its words from. What kalka records about a document (its `kalka_` keys, releases, approvals, proposals) is the administrative layer, in [documents.md](documents.md); `trace.md` defines the trace block in full.

A document names its format once, in the frontmatter: `kalka_format: 1`, covering both its `kalka_` keys and the language of its typed blocks ([documents.md](documents.md)). Absent, it is 1, the one format this kalka reads; any other value shows the typed blocks as code (`format-unknown`, DOC04). Until kalka 1.0 the format stays 1 and the language changes in place.

## 1. Design

- **One line, one value.** A list is a repeated keyword. There is no nesting beyond one indented level, no quoting and no escaping. A long text may continue on lines indented by four spaces.
- **Readable as plain text.** A block reads as sentences: `term copy: One physical item of a title that can be lent`.
- **Hard to drift from.** Keywords are lower case, singular whole words, only at the start of a line. Familiar formats an author or an agent might slip into, Gherkin (`Scenario:`, `Given`) and YAML (`- id:`, `lanes:`), are recognised and reported with the form to write (`foreign-format`, SYNTAX01).
- **Every mistake names its fix.** Each lexical rule says what to write instead, and most carry the replacement line.

## 2. The fence

```ebnf
info = kind ;
kind = "goals" | "invariants" | "glossary" | "trace" | "walkthrough" ;
```

- The fence names the block and nothing else. A word after the kind, such as a version, is warning `word-after-kind` (SYNTAX05), whose fix removes it; the block is read all the same.
- A block inside a list item or a quote is not a typed block: it stays code.
- The language grows by adding: a keyword a reader does not know is ignored with a warning (`unknown-keyword`, SYNTAX07), so a document written for a newer kalka still reads, less the new lines. A change that cannot be read that way raises `kalka_format`.

## 3. Lines

Inside the fence every line is one of:

```ebnf
block     = { line } ;
line      = blank | header , nl | attribute , nl | continued , nl ;
blank     = { " " } , nl ;
header    = item | section | decl ;                   (* in column 0 *)
item      = keyword , " " , name , ": " , text ;       (* step B1: A member returns a copy *)
section   = keyword , " " , text ;                     (* lane business *)
decl      = keyword , " " , ref ;                      (* for library.loans *)
attribute = "  " , keyword , " " , value ;             (* exactly two spaces *)
continued = "    " , text ;                             (* four spaces: more of the text above *)
value     = text | ref | ref , ": " , label | term ;
keyword   = lower , { lower | "-" } ;
name      = id | term ;
id        = letter , { letter | digit | "-" | "_" } ;   (* at most 32 characters *)
term      = word , { " " , word } ;                    (* ends at the first ": " *)
ref       = { any character but space } ;
text      = any characters, not empty ;
```

- A header line starts in column 0; an attribute line is indented by exactly two spaces and belongs to the item above it. There is no third level (`wrong-indentation`, SYNTAX03), and an attribute with no item above it is `attribute-without-item` (SYNTAX13).
- A line indented by four spaces continues the text just above it: an item's text, or an attribute's free text (`why`, `says`, `how`). It is joined to it with one space; line breaks are not kept, since a value is a sentence and paragraphs belong in the prose. A reference, a declaration and a section cannot be continued, and a blank line ends the text (`wrong-indentation`, SYNTAX03).
- The keyword is the first word. Never put a colon after it: `why because`, not `why: because` (`colon-after-keyword`, SYNTAX09). Capitals are `keyword-not-lowercase` (SYNTAX08).
- The value is the rest of the line. Free text may hold commas, colons, quotes and `#`; leading and trailing spaces are dropped. An empty value is `value-missing` (SYNTAX14).
- A reference has no spaces (`reference-with-spaces`, SYNTAX17). A labelled reference (`next C3: queue not empty`) is a reference, `: `, and a free-text label.
- Tabs are `tab-in-block` (SYNTAX02); the fix writes two spaces.
- There are no comments (`comment-in-block`, SYNTAX04): a line starting with `#` or `//` is an error. Say it in the prose around the block.
- A keyword of your own starts with `x-` and is ignored without a warning. Any other unknown keyword is ignored with warning `unknown-keyword` (SYNTAX07), which suggests the nearest known one.
- A keyword with multiplicity one, written twice under one item, is `keyword-repeated` (SYNTAX11). A keyword with a fixed set of values (`change`) given another word is `value-not-allowed` (SYNTAX15).

## 4. The keyword table

| Block | Header | Kind | Attributes (`*` repeatable) |
|---|---|---|---|
| `goals` | `goal <id>: <text>` | item | `realizes*` |
| `invariants` | `for <node>` | declaration, first line | none |
| | `invariant <id>: <statement>` | item | `why` |
| | `retires <id>` | declaration, in a `for` block | none |
| `glossary` | `for <node>` | declaration, first line | none |
| | `term <term>: <definition>` | item | `form*`, `alias*`, `see*` |
| | `retires <term>` | declaration, in a `for` block | none |
| `trace` | `lane <name>` | section | none |
| | `step <id>: <text>` | item | `next*`, `back*`, `realizes*`, `ref`, `guards*`, `requires*`, `ensures*`, `ends*`, `changes*`, `why`, `change` |
| `walkthrough` | `stop <id>: <text>` | item | `says`, `shows*`, `how`, `without*` |

| Attribute | Value | Meaning |
|---|---|---|
| `realizes` | ref | The one upward link. In `goals`: a goal it serves, of its own document (`G1`) or of a plan node above (`parent#G1`). In `trace`: a step in a lane above, or, from a step of the first lane, a goal. |
| `why` | text | Why it holds, or why the step exists. |
| `form` | text | Another form of the term (a plural). |
| `alias` | text | A word people also use that the plan should not (`alias-used`, MODEL16). |
| `see` | term | A related term of the same glossary or of a domain above. |
| `next`, `back` | ref, optional label | A following step, or a step the flow returns to. |
| `ref` | ref | `scheme:payload`, resolved by a plugin. For `gh:` the frontmatter says where it points: `repo` and `base_sha` ([documents.md](documents.md#references-into-code)). |
| `guards` | ref | An invariant the step keeps true. |
| `requires` | condition | A condition that must hold before the step runs: `<id>`, with `: <text>` where it is first named. |
| `ensures` | condition | A condition that holds once the step is done, in the same form. |
| `ends` | condition | A condition that no longer holds once the step is done, in the same form. |
| `changes` | text | A glossary term the step modifies. |
| `change` | `new`, `modified`, `removed` | What the plan does to the step. |
| `says` | text | The story at this stop. |
| `shows` | ref | What the stop is about: a step, a goal or an invariant. |
| `how` | text | A sentence or two beside the code. |
| `without` | ref | A step the story takes away. |

## 5. References

| Form | Names | Example |
|---|---|---|
| `<id>` | an item of the same document | `realizes B1`, `realizes G1`, `guards N1` |
| `parent#<id>` | a goal or invariant of the nearest plan node above that has that name: the parent (`kalka_parent`), else its parent, and so on | `realizes parent#G1`, `guards parent#E1` |
| `[<team>/]<domain>#<id>` | an invariant of a domain node on the document's domain path; the team is needed only when nodes of two teams share the name (`domain-needs-team`, MODEL11) | `guards library.reservations#R1`, `guards platform/library#L1` |
| `[<team>/]<domain>#<term>` | a term, qualified, in prose, where two named domain nodes define it differently (`word-ambiguous`, MODEL15); the team is needed only when nodes of two teams share the name | `library.fines#hold`, `platform/library#hold` |

Every reference behaves the same wherever it is written, in a block or in prose: the app shows the item's text, where it comes from and its state on hover, and goes to it on a click. A reference in prose is only that: it links and says, and claims, guards or realizes nothing; only the attributes of typed blocks do.

`parent` is reserved: no domain may be named so (`domain-name-reserved`, DOC10). A domain name is a path of lower-case segments joined by dots, `library.reservations`; a subdomain's name starts with its parent's (`subdomain-name-mismatch`, DOC21).

## 6. Names and anchors

An id starts with a letter and uses letters, digits, `-` and `_`, at most 32 characters (`name-invalid`, SYNTAX16).

**One set of names.** Goals, invariants, trace steps, conditions, stops and terms share one set of names in a document, so a reference names one thing: the same name twice is `name-used-twice` (MODEL01), a term clashing with an id regardless of case (terms match regardless of case), and two steps of one trace block are `name-used-twice` (MODEL01). Two ids that differ only in letter case, `G1` and `g1`, are two names and a warning (`names-differ-in-case`, MODEL02). Names of other documents are reached by qualified references (section 5) and never clash.

**Names, not numbers.** kalka gives no meaning to `G1` or `N1` and keeps no numbering: an id is a name like a term's. Reviewers' comments are anchored to `§<heading slug>#<id>`, so a comment stays with the name. A later release that gives the name another meaning marks the comment as written on an earlier version (`comment-on-earlier-version`, DOC42), and a reference into a domain resolves at the version it pins, so a name the domain later reuses is read as a change of that item. When a newer version of a pinned domain changes or retires an item the plan uses, the checker lists each with the text before and after (`domain-newer`, DOC26).

## 7. The blocks

### 7.1 goals

The outcomes a plan node wants (specification 6.18). There is one kind of item at every level: an epic's goals, a story's, and the concrete cases at the bottom are all goals.

```goals
goal G1: The queue head learns that a copy is waiting for them
goal G2: A held copy is not lent to anyone else

goal AC1: When a copy whose title has two open reservations is returned,
    the queue head gets one email and the second member gets nothing
  realizes G1
```

A goal `realizes` a goal of its own document or one of a plan node above, `parent#<id>`; anything else is `realizes-not-a-goal` (MODEL33), and a name no such goal has is `unknown-goal` (MODEL05). Own goals that realize each other in a circle are `goal-cycle` (MODEL35). A step of the first lane of a trace may realize a goal too (section 7.5).

The goals that realize no other goal of the document are its top; the leaf goals, those nothing below realizes, are the acceptance level. A concrete case is a goal of its own, said as the outcome that is true when it is done: its steps belong to the test, not to the plan, and Gherkin in a block is `foreign-format` (SYNTAX01).

States are computed, never written: a goal is claimed when a goal or a step realizes it, else unclaimed. An unclaimed goal is a warning (`goal-unclaimed`, MODEL36) only where something is meant to realize it: the document has documents below it, or a trace. kalka says only what is written; it cannot tell whether a goal is met.

### 7.2 invariants

What must hold (specification 6.15). `I1`, `I2`… is the advised form of the ids. A document has at most 100 invariants (`too-many-items`, SYNTAX31). A statement is one sentence, at most 300 characters advised (`text-too-long`, SYNTAX32).

```invariants
invariant N1: A copy on hold is never put back on the shelf
  why the queue head would lose it
```

A plan answers for its own invariants, for the invariants its trace steps `guards` (its own, `parent#<id>` or `<domain>#<id>`), and for the items of its `for` blocks (7.3); nothing else counts. Where it has a trace, an own invariant no step guards is `invariant-unguarded` (MODEL37), steps with `change removed` not counted; the rule waits while a trace has an error. How an invariant is tested belongs to the tests, not to the plan: kalka cannot check such a claim, so the language has no keyword for it.

### 7.3 What a plan does to its domains

A blueprint's own invariants and terms are the plan's: they hold for its work and sit below its domain path, never replacing a word or rule there (`term-redefined`, MODEL17). What the plan does to a domain node is said in a block whose first line is `for <node>` (`for-misplaced`, SYNTAX25), naming a node on the blueprint's domain path or a new child of one (`for-off-path`, MODEL39). In it items are named plainly, as the node names its own: an item with a name the node has at the pinned version changes that item, and any other is new to the node, and a changed one is named `L3` or, as before, `library.loans#L3` in the plan: both say the text the plan gives it; `retires <name>` removes one, an invariant by its id, a term by its name (`retires-unknown-item`, MODEL09 when the node has no such item). Change and new are not written; the checker labels each item with what it does (`for-item-effect`, MODEL40): new, changes it with the text it has now, or retires it with the text it removes. `retires` outside a `for` block is `retires-without-for` (SYNTAX26). Domain documents use none of these (`for-in-domain`, SYNTAX27): their history is their versions. Nor do they point at code: a step's `ref` in a domain document is `ref-in-domain` (SYNTAX19).

```invariants
for library.loans

invariant N1: Online and desk renewals give the same due date
invariant L3: A loan is renewed at most three times
retires L5
```

```glossary
for library

term renewal: Another loan period for a copy already lent
retires overdue slip
```

Here `L3` is a name library.loans has, so the plan changes it; `N1` and `renewal` are new. To rename a term, write the new term with the old word as an `alias` if people should stop using it, and `retires` the old one. A `for` may also name a new child of a node on the path, `for library.renewals`: the items are then the first content of a subdomain to found. Bare, the new node is in the blueprint's own team; `platform/library.renewals` puts it in platform. A node of that name that exists there already, off the path, is `for-off-path` (MODEL39), and so, for a bare name, is one in the parent's team.

What the domain makes of the items is the domain owner's decision, recorded outside the language ([documents.md](documents.md), section 3). The checker says per item what became of it: adopted and released with its name there (`adopted-released`, DOC33), adopted (`adopted-unreleased`, DOC32), declined with the reason (`proposal-declined`, DOC31), or still open (`proposal-open`, DOC30). An adopted item keeps the plan's name unless the owner gives another. Once it is released, later plans reference it in the domain instead of repeating it.

### 7.4 glossary

The shared words of a domain, or of a plan (specification 6.16). Text is linked against the whole path it rests on: a domain document against its own terms and those of every node above it, a blueprint against its domain path's and its own.

```glossary
term queue head: The member whose reservation is first in the queue
  form queue heads
  alias next in line
  see member
```

A term's name may hold spaces, but no `#` (`name-invalid`, SYNTAX16), and ends at the first `: `. It has at most 60 characters (`term-too-long`, SYNTAX33), and its definition at most 400 advised (`text-too-long`, SYNTAX32). A document has at most 500 terms (`too-many-items`, SYNTAX31). A word names one entry: the same term, form or alias in two entries is `word-used-twice` (MODEL03). A definition may continue on lines indented four spaces.

**Renaming a term.** There is no rename keyword. In a `for` block, write the new term, give the old word as an `alias` if people should stop using it (the checker then points it out, `alias-used`, MODEL16), and `retires` the old term:

```glossary
for library

term borrowing: One copy lent to one member
  alias loan
retires loan
```

### 7.5 trace

One process at one or more levels, most abstract first, and the links between them. Defined in full in [`trace.md`](trace.md).

```trace
lane business
step B1: A member returns a copy
  next B2
step B2: The queue head is told the copy waits for them
  realizes AC1

lane code
step C1: Record the return
  realizes B1
  next C2
  ref gh:src/loans/returns.py#L30-L77
step C2: Send the hold email
  realizes B2
  ref gh:src/holds/notify.py#L9-L40
```

A step may also have a contract. `requires`, `ensures` and `ends` name *conditions*, local facts of the block such as `ensures returned: the loan is closed`, that a step needs, makes true or makes untrue; `changes` names a glossary term the step modifies. kalka compares the names and walks the flow: it lists a condition not established on every route or ended before it is needed, a promise no lower step provides, an invariant that mentions a changed term and is not guarded, and a goal some route misses (`trace.md`, 5.5). It never reads a condition's text.

An invariant always holds; a goal holds eventually, once a step reaches it; a condition holds locally, between the step that makes it true and the steps that need it.

### 7.6 walkthrough

One way through a trace, told as a story for somebody who sees the system for the first time (specification 6.23). It is read one stop at a time.

```walkthrough
stop W1: Some members already have their email
  says The job may have stopped halfway and started again. A second
    email about the same loan would only annoy the member. So the job
    leaves out everybody it has reminded today.
  shows C2
  how The filter runs before the first email goes out.
```

A walkthrough is named by the heading above it, or by the document when there is none. A document can have several, each under its own heading. `W1` and `V1` are advised forms of the ids. A stop's text has at most 100 characters advised, `says` and `how` 400 each (`text-too-long`, SYNTAX32), and a block at most 40 stops (`too-many-items`, SYNTAX31).

**`shows`** names a step of any trace of the document, a goal of the document or `parent#<id>`, or an invariant in every form `guards` takes. A step above the last lane also brings the steps that realize it, for their code. A name that nothing has is `unknown-step` (MODEL04), or `unknown-goal` (MODEL05) for `parent#<id>` and `unknown-invariant` (MODEL06) for a domain's. A step of another plan cannot be named: a trace stands on its own. The story can name the other plan in words.

**`without C2`** reads the trace as if C2 had `change removed`: the flow goes through it, and it does nothing (`trace.md`, 5.5). The stop then *finds* every divergence, and every `invariant-unguarded` (MODEL37), that is there without the step and not with it. Two are the same when their class, step and names are; the route does not count, and *expanded* is left out. Several `without` lines take all their steps away together. What a stop finds belongs to the stop. It is no finding about the plan: `kalka check` does not list it.

**A walkthrough claims nothing.** It realizes no goal, guards no invariant and changes no divergence. Taking it out of a document changes no other finding about that document.

What kalka says about a walkthrough:

- `stop-incomplete` (MODEL41): a stop has no `says`, or shows nothing.
- `without-finds-nothing` (MODEL42): the step is not needed, or the trace does not say what it is for.
- `steps-not-told` (MODEL43), a note: the steps that no walkthrough tells.
- `stop-older-than-step` (MODEL44), a note with `kalka check --base <commit>`: a step changed since, and the stop that names it did not.

While a trace of the document has an error, its steps are not known: names in stops are then not judged. kalka cannot tell whether a story is true.

## 8. Lexical rules

| Rule | Id | Severity | Condition |
|---|---|---|---|
| `foreign-format` | SYNTAX01 | error | Gherkin or YAML: `Scenario:`, `Given`, `When`, `Then`, `And`, `- id:`, `lanes:`. The message says the form to write: a scenario is a goal. |
| `tab-in-block` | SYNTAX02 | error | A tab. Fix: two spaces. |
| `wrong-indentation` | SYNTAX03 | error | An indentation other than 0 or 2 spaces, or 4 to continue the text above. |
| `comment-in-block` | SYNTAX04 | error | A comment line. |
| `word-after-kind` | SYNTAX05 | warning | A word after the block kind on the fence; the fix removes it. |
| `block-empty` | SYNTAX06 | error | A block with no items. |
| `unknown-keyword` | SYNTAX07 | warning | An unknown keyword, not starting with `x-`; ignored, with the nearest known one suggested. |
| `keyword-not-lowercase` | SYNTAX08 | error | A keyword with capitals. Fix: lower case. |
| `colon-after-keyword` | SYNTAX09 | error | A colon after a keyword. Fix: drop it. |
| `keyword-misplaced` | SYNTAX10 | error | A keyword on the wrong level: an attribute in column 0, a header indented. |
| `keyword-repeated` | SYNTAX11 | error | A keyword of multiplicity one written twice under one item. |
| `header-incomplete` | SYNTAX12 | error | A header line without its parts: `step <id>: <text>`, `lane <name>`, `for <node>`. |
| `attribute-without-item` | SYNTAX13 | error | An attribute line with no item above it. |
| `value-missing` | SYNTAX14 | error | A keyword with no value. |
| `value-not-allowed` | SYNTAX15 | error | A value that is not one of the allowed words. |
| `name-invalid` | SYNTAX16 | error | An id that does not match the id grammar, or an invariant or term named as a reference, `library#L3`. |
| `reference-with-spaces` | SYNTAX17 | error | A reference with spaces; one reference per line. |
| `name-used-twice` | MODEL01 | error | A name used twice in the document (section 6). |

## 9. Knowledge paths

A document reads its words and invariants from its *knowledge path*: every domain node it rests on, up to the roots, then the plan nodes above it.

- **The domain path.** A top-level blueprint rests on the domain nodes its `kalka_parent` pins; a story rests on its epic's. A node's parent is the version it pins, so a path is the chain from the pinned node to the root, each at the version pinned. Nodes are named `<team>/<domain>`: a tree may span teams.
- **Inheritance.** A document may use every term and name every invariant of every node on its paths. A subdomain only adds: redefining an inherited word is `term-redefined` (MODEL17), repeating its entry unchanged is `term-repeated` (MODEL19), and narrowing one is an invariant that says it in the inherited words. A term's hover lists the invariants on the paths that mention it, those of the plan nodes and the document's own included: one the plan changes in the plan's words, one it retires not.
- **Plan nodes.** An epic's own terms and invariants are on its stories' path. A story redefining one is `term-redefined` (MODEL17); repeating it unchanged is `term-repeated` (MODEL19). An entry with the same definition and a further form, alias or `see` is `term-redefined` (MODEL17) too: it changes the entry above, which is done there or in a `for` block.
- **The plan's own words.** Terms and invariants in blocks without `for` are the plan's: an implicit subdomain below its path that holds only for its work. They add; they never replace a word of the path (`term-redefined`, MODEL17).
- **Names.** A bare domain name resolves through the paths. Where nodes of two teams on them share a name, the reference needs its team, `platform/library#L1` (`domain-needs-team`, MODEL11). A node off the paths is `unknown-invariant` (MODEL06).
- **Several nodes.** Where two pinned nodes define a word differently, a use of it is qualified, `library.fines#hold`, with the team where nodes of two teams share the name, `platform/library#hold` (`word-ambiguous`, MODEL15). A node two paths pin at different versions is read at the newer (`ancestor-versions-differ`, DOC22), its words and its invariants alike: a word the newer version dropped is no word of the path.

## 10. Rules

A line with a lexical error is reported and skipped, and the rest of its goals, invariants or glossary block is read; a trace block with one is not read and is shown as code. The rules are listed in [`rules.md`](rules.md) by the question they answer: `SYNTAX`, how a block is written; `MODEL`, whether what it says holds together; `DOC`, the document round it; [`errors.md`](errors.md) says what each severity asks of you.
