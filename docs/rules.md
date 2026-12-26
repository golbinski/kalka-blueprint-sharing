# kalka rules

<!-- Generated from internal/rules; run `go test ./internal/rules -update`. -->

Every diagnostic of `kalka check` and of the app is one of these rules (specification 6.17), shown as its name with its id: `unknown-step (MODEL04)`. `kalka check --explain` takes either and prints what the rule means, why it exists, and a wrong and a right example. How diagnostics, command errors and exit codes fit together is in [errors.md](errors.md).

The category says where to look for the fix; the severity says what to do:

| Severity | What it means | kalka check exits |
|---|---|---|
| `blocking` | The file cannot be signed or merged safely: publishing, releasing, transfers, a change of owner and splitting off a seed refuse it. | 1 |
| `error` | The document says something wrong. Publish and Release show it and ask "anyway?". | 1 |
| `warning` | Most likely a mistake. Nothing asks. | 2 (1 with `--strict`) |
| `unchecked` | A rule could not run because what it needs is not here; the message says what is missing. | 0 |
| `note` | A fact about the document, not a problem: shown with `--verbose` and in the app. | 0 |

## SYNTAX

Is the block **written** the way the language wants? The language is in [language.md](language.md).

**Lines and keywords**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `foreign-format` | `SYNTAX01` | error | The block drifts into a familiar format: Gherkin (`Scenario:`, `Given`, `When`, `Then`, `And`) or YAML (`- id:`, `lanes:`). The message, and where it can a fix, shows the form to write. A scenario is said as a goal, the outcome that is true when it is done, and its steps are left to the test. |
| `tab-in-block` | `SYNTAX02` | error | A line of a typed block holds a tab. The fix replaces each tab with two spaces. |
| `wrong-indentation` | `SYNTAX03` | error | A line is indented by something other than nothing (a header), two spaces (an attribute) or four spaces (the text above, continued). Four spaces with no text above to continue, after a reference for instance, is this error too. |
| `comment-in-block` | `SYNTAX04` | error | A line of a typed block starts with `#` or `//`. |
| `word-after-kind` | `SYNTAX05` | warning | The fence names the block and something more, such as a version. The block is read all the same; the fix removes the word. |
| `block-empty` | `SYNTAX06` | error | A typed block has no items. |
| `unknown-keyword` | `SYNTAX07` | warning | A line starts with a word that is not a keyword of the block and does not start with `x-`; the line, and for a header its attributes, is ignored. The message names the nearest keyword. |
| `keyword-not-lowercase` | `SYNTAX08` | error | A keyword is written with capitals. The fix writes it in lower case. |
| `colon-after-keyword` | `SYNTAX09` | error | A keyword is followed by a colon, as in YAML. The fix removes the colon. |
| `keyword-misplaced` | `SYNTAX10` | error | An attribute keyword starts a line in column 0, or a header keyword is indented. |
| `keyword-repeated` | `SYNTAX11` | error | A keyword that takes one value (`why`, `ref`, `change`) appears twice under one item; the second is ignored. |
| `header-incomplete` | `SYNTAX12` | error | A header is not `<keyword> <name>: <text>` (an item) or `<keyword> <text>` (a section): the name, the colon or the text is missing. |
| `attribute-without-item` | `SYNTAX13` | error | An indented attribute line comes before any item it could belong to. |
| `value-missing` | `SYNTAX14` | error | A keyword has no value after it, or a label after `: ` is empty. |
| `value-not-allowed` | `SYNTAX15` | error | A trace step's `change` is not `new`, `modified` or `removed`. |
| `name-invalid` | `SYNTAX16` | error | The name of an invariant, goal or step is not an id: a letter, then letters, digits, `-` and `_`, at most 32 characters. Or an invariant or a term is named as a reference, `library#L3`: in a `for` block, too, an item has its plain name, since the block says whose it is. |
| `reference-with-spaces` | `SYNTAX17` | error | A keyword of type reference has a value with spaces, or several references on one line. |

**What a block may hold**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `ref-invalid` | `SYNTAX18` | warning | `ref` is not of the form `scheme:payload`. |
| `ref-in-domain` | `SYNTAX19` | warning | A trace step of a domain document has a `ref`. |
| `trace-without-heading` | `SYNTAX20` | warning | The block has no heading above it, so its steps cannot be commented on. |
| `step-before-lane` | `SYNTAX21` | error | A step comes before the first `lane` line. |
| `no-steps` | `SYNTAX22` | error | The block has lanes and no steps. |
| `lane-empty` | `SYNTAX23` | warning | A lane has no steps. |
| `lane-name-invalid` | `SYNTAX24` | error | A lane name is longer than 40 characters, or a lane is opened twice. |
| `for-misplaced` | `SYNTAX25` | error | `for` is not the first line of its block, or a block has two; the line is ignored. |
| `retires-without-for` | `SYNTAX26` | error | A `retires` line is in a block without `for`; it is ignored. |
| `for-in-domain` | `SYNTAX27` | warning | A domain document's glossary or invariants block uses `for` or `retires`, which say what a blueprint does to a domain; they are ignored. |

**Limits**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `too-many-lanes` | `SYNTAX28` | error | More than 5 lanes. A trace has 1 to 5, most abstract first; with one lane it tells a process once and has nothing to compare. |
| `many-steps` | `SYNTAX29` | warning | More than 20 steps. |
| `too-many-steps` | `SYNTAX30` | error | More than 40 steps. |
| `too-many-items` | `SYNTAX31` | warning | The glossary has more than 500 terms, the document more than 100 invariants, or a walkthrough more than 40 stops; the rest are not read. |
| `text-too-long` | `SYNTAX32` | warning | A text is longer than advised: a step's text or the text of a condition over 100 characters, a step's `why` over 300, the label of an edge over 40, a term's definition over 400, an invariant's statement over 300, a stop's text over 100, its `says` or `how` over 400. |
| `term-too-long` | `SYNTAX33` | error | A term is longer than 60 characters. |

## MODEL

Does what the plan **says** hold together: its names and words, the flow, the links? See [language.md](language.md), [trace.md](trace.md) and [core-model.md](core-model.md).

**Names and words**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `name-used-twice` | `MODEL01` | error | Two items of the document have one name: goals, invariants, trace steps, conditions, stops and terms share one set of names, so a reference names one thing. A term clashes with an id regardless of case. |
| `names-differ-in-case` | `MODEL02` | warning | Two ids of the document, of goals, invariants, trace steps or conditions, differ only in letter case. They are two names; a reference is written in the letters of the one it means. |
| `word-used-twice` | `MODEL03` | error | A term, form or alias is the same (ignoring case) as a term, form or alias of another entry of the document. |
| `unknown-step` | `MODEL04` | error | `next`, `back` or `realizes` names an id that is not a step of the block, nor, for `realizes`, a goal. Or `shows` of a stop names no step, goal or invariant of the document, or `without` no step. While a trace of the document has an error, the names in stops are not judged. |
| `unknown-goal` | `MODEL05` | error | `realizes <id>`, on a goal or a step of the first lane of a trace, names no goal of its own document; or `realizes parent#<id>` names a goal no plan node above has; or `shows parent#<id>` of a stop names neither a goal nor an invariant there. `parent#<id>` names the nearest plan node above with that goal; the parent must be here. |
| `unknown-invariant` | `MODEL06` | error | A `guards` line, or `shows` of a stop, names an invariant that does not exist: an unknown id, `parent#<id>` that no plan node above has, or a domain that is not on the path from the pinned domain node to the root. In a story whose epic is not here, references to domains are not judged. |
| `unknown-term` | `MODEL07` | warning | `see` names a word that is not a term of the same glossary, or of a domain above it. |
| `changes-unknown-term` | `MODEL08` | warning | A `changes` value matches no term, form or alias of the glossary on the document's knowledge path. Not run when a document on that path is not here. |
| `retires-unknown-item` | `MODEL09` | error | `retires` names an item the node of its `for` block does not have at the pinned version: an invariant by its id, a term by its name. |
| `parent-reference-without-parent` | `MODEL10` | error | The document writes `parent#<id>` and has no `kalka_parent:`. |
| `domain-needs-team` | `MODEL11` | error | A reference, `for` or `retires` names a domain node by its name alone, and nodes of two teams on the domain paths have that name. |
| `reference-repeated` | `MODEL12` | warning | An id is named twice by one keyword of a step. |
| `ref-unresolved` | `MODEL13` | warning | With --with-plugins: a trace `ref` has no plugin or does not resolve. |
| `ref-stale` | `MODEL14` | warning | With --with-plugins: a plugin warns about a reference, for example that its lines changed since the plan was written. |
| `word-ambiguous` | `MODEL15` | error | The document names several domain nodes, two of them define the same word differently, and the text uses it without saying which: `library.reservations#hold`, or `platform/library#hold` where nodes of two teams share the name. |
| `alias-used` | `MODEL16` | warning | The text uses an alias of a glossary term; the diagnostic offers the term as a replacement. |
| `term-redefined` | `MODEL17` | error | A subdomain, or a blueprint's own glossary outside a `for` block, defines a term, form or alias that a domain on its path already defines, with another definition or with a form, alias or `see` that one lacks. |
| `inherited-item-redefined` | `MODEL18` | error | The document defines an invariant with the id of one it inherits from a plan node above it. Or, in a `for` block, it adds, changes or retires an item of a domain node, an invariant or a term, of which a plan node above already says so. |
| `term-repeated` | `MODEL19` | note | A subdomain, or a blueprint's own glossary, defines a term the same way the domain path or a plan node above already does, and adds no form, alias or `see`. |
| `term-shared-by-siblings` | `MODEL20` | note | Two subdomains with the same parent define the same term the same way. |

**Flow and conditions**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `edge-across-lanes` | `MODEL21` | error | `next` or `back` names a step in another lane. |
| `next-to-itself` | `MODEL22` | error | `next` names the step itself. |
| `next-cycle` | `MODEL23` | error | The `next` edges form a cycle. |
| `back-goes-forward` | `MODEL24` | error | `back` names a step that is neither the step itself nor one before it. |
| `lane-disconnected` | `MODEL25` | warning | The steps of a lane fall into groups that no `next` or `back` edge joins. A group of removed steps only does not count. |
| `next-unlabelled` | `MODEL26` | warning | A step has several `next` edges and only some have a label. |
| `back-unlabelled` | `MODEL27` | warning | A `back` edge has no label. |
| `condition-text-repeated` | `MODEL28` | warning | A condition of `requires`, `ensures` or `ends` is given a text a second time in the block; the second text is ignored. |
| `condition-without-text` | `MODEL29` | note | A condition is named in `requires`, `ensures` or `ends` and no line of the block says what it means. |
| `condition-required-and-ensured` | `MODEL30` | warning | A step names one condition under both `requires` and `ensures`. |
| `condition-ended-and-ensured` | `MODEL31` | warning | A step names one condition under both `ends` and `ensures`. The condition counts as true after the step. |

**Links: `realizes` and `guards`**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `realizes-not-above` | `MODEL32` | error | `realizes` names a step that is not in a lane above, or a step below the first lane names a goal, `G1` or `parent#G1`. |
| `realizes-not-a-goal` | `MODEL33` | error | A goal's `realizes` names neither a goal of its own document (`G1`) nor one of a plan node above (`parent#G1`). |
| `realizes-redundant` | `MODEL34` | warning | A step realizes a step directly and also through another step it realizes. Steps with `change removed` do not count. |
| `goal-cycle` | `MODEL35` | error | Following the `realizes` of a document's own goals leads back to the goal it started from. |
| `goal-unclaimed` | `MODEL36` | warning | Nothing realizes the goal, where something is meant to: the document has documents below it whose goals or steps could name it, or a trace whose first lane could. A document with neither is the acceptance level, and its goals get no warning. Held back while a trace of the document, or of one below it, has an error, since a step of it may realize the goal. Reported the same whether the document is a draft or approved. |
| `invariant-unguarded` | `MODEL37` | warning | The document has a trace, and no step lists one of its own invariants under `guards`. A step with `change removed` does not count. Held back while a trace of the document has an error, since the guard may be in it. Another document's invariant is the plan's concern only where a step guards it. |
| `step-without-why` | `MODEL38` | warning | A live step outside the first lane realizes nothing and has no `why`. |

**Changes to a domain**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `for-off-path` | `MODEL39` | error | A `for` block names a domain node that is neither on the blueprint's domain path nor a new child of a node on it; or it names a child that exists here already, off the path, which it would found a second time. A bare new child is in the blueprint's own team; one of that name in its parent's team is reported too. |
| `for-item-effect` | `MODEL40` | note | Each item of a `for` block, labelled by what it does to the node at the pinned version: new (a name the node does not have), changes (a name it has, with the text it has now), or retires (with the text it removes). |
| `stop-incomplete` | `MODEL41` | warning | A stop of a walkthrough has no `says`, or shows nothing. |
| `without-finds-nothing` | `MODEL42` | warning | `without` of a stop takes steps away, and the trace then has no divergence and no unguarded invariant that it does not have with them. Not run while a trace of the document has an error. |
| `steps-not-told` | `MODEL43` | note | No walkthrough of the document tells these steps. It looks at the lowest lane from which a stop shows a step; a step is told when a stop shows it, or shows a step that it realizes, directly or through others. A step with `change removed` does not count, and a trace that no walkthrough shows a step of gets no note. |
| `stop-older-than-step` | `MODEL44` | note | Only with `kalka check --base <commit>`: a step that a stop names in `shows` or `without` changed since that commit, in its text or a line other than `ref`, and the stop did not. |

## DOC

Is the **document** in order: its frontmatter, parents, versions, proposals and review log? See [documents.md](documents.md).

**The file and its keys**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `file-unreadable` | `DOC01` | blocking | The file cannot be read, is not UTF-8 text kalka can parse, or is over the limits (2 MiB). |
| `frontmatter-not-closed` | `DOC02` | blocking | The file opens frontmatter with `---` and never closes it, so all of it is read as body. |
| `body-not-closed` | `DOC03` | blocking | The body ends inside an unclosed code fence or HTML block. |
| `format-unknown` | `DOC04` | error | `kalka_format:` names a format this kalka does not read: anything but 1. The typed blocks are shown as code. |
| `kalka-id-invalid` | `DOC05` | blocking | `kalka_id:` is not a version 4 UUID. |
| `owner-missing` | `DOC06` | blocking | The document has a `kalka_id:` and a `kalka_team:` but no `kalka_owner:`. Either alone needs no owner: an id names a document of a project folder for `kalka_parent`, a team names the team of a domain copied into a repository. |
| `owner-invalid` | `DOC07` | blocking | `kalka_owner:` is not an email address. |
| `parent-invalid` | `DOC08` | warning | An item of `kalka_parent:` is not what the document can name: a blueprint names a parent plan node by its `kalka_id`, or domains as pins `<team>/<domain>@v<N>`; a domain document names the version of its parent domain, `<team>/<domain>@v<N>`. A document that belongs to no team can also name a domain without a version, `<domain>`. The item is ignored. |
| `domain-name-invalid` | `DOC09` | warning | A domain document (`kalka_kind: domain`) has no valid `kalka_domain:` name: segments of lower-case letters, digits and dashes, a subdomain's joined by dots. |
| `domain-name-reserved` | `DOC10` | error | A domain document is named `parent`, the reserved name of the parent plan node in references. |
| `domain-version-invalid` | `DOC11` | warning | `kalka_version:` of a domain document is not a positive number. |
| `domain-key-on-blueprint` | `DOC12` | warning | A blueprint has `kalka_domain:`, which is a domain document's own name; it is ignored. A blueprint names the domains it rests on in `kalka_parent:`. |
| `issue-invalid` | `DOC13` | warning | `kalka_issue:` is not `<scheme>:<issue>`: a plugin scheme, a colon and the issue's key, with no spaces. |
| `issue-plugin-unknown` | `DOC14` | note | `kalka_issue:` names a scheme no plugin shipped with kalka handles; a plugin installed for it may. |
| `archive-time-invalid` | `DOC15` | warning | `kalka_archived:` is not a UTC time; the blueprint is not treated as archived. |
| `not-published` | `DOC16` | note | The document has no `kalka_id:`: it is in no team yet, and publishing gives it one. |

**Parents**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `parent-not-found` | `DOC17` | error | `kalka_parent:` names a document that is not here, or a plan node further up names one that is not. |
| `parent-cycle` | `DOC18` | error | Following `kalka_parent:` leads back: from a plan node to itself, or from a domain node to itself, at any of its versions. |
| `two-parents` | `DOC19` | error | `kalka_parent:` names more than one plan node; only the first is followed. |
| `story-names-domains` | `DOC20` | error | `kalka_parent:` names a parent plan node and domain pins too. A story takes its epic's domains and names none of its own; the pins are ignored. |
| `subdomain-name-mismatch` | `DOC21` | error | A domain node's name does not start with its parent's name and a dot. |
| `ancestor-versions-differ` | `DOC22` | warning | Two domain nodes the document names pin different versions of a common ancestor; the message shows both paths. |

**What is not here, and what is newer**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `plans-not-here` | `DOC23` | unchecked | Only the files checked were read, with no folder to look plan nodes up in, and a parent, an ancestor or the children the rules need are not among them, so those rules were not run. Or a document below has a trace with an error, so whether its steps realize a goal is not known. |
| `domain-not-here` | `DOC24` | unchecked | A domain version the document rests on is not available: one that its `kalka_parent:`, or its epic's, names, or one further up on the path to the root. The rules that need it were not run. |
| `parent-domain-newer` | `DOC25` | note | A domain node pins an older version of its parent than the newest held. |
| `domain-newer` | `DOC26` | note | A newer version of the referenced domain node is available, and it changes a term or an invariant the document uses. A newer version that changes nothing the document uses is not reported. For a domain without a version, in a project folder, `kalka check --base <commit>` reports what changed since that commit. |
| `domain-moved` | `DOC27` | note | A pin names a domain whose document moved to another team; the old versions keep resolving where they are kept. The fix repins to the first version in the new team. |
| `invariant-gone-in-newer` | `DOC28` | note | A blueprint references a domain invariant that a newer version of the domain no longer has. Also shown to the domain owner releasing that version, listing the held blueprints concerned. |
| `alias-in-new-version` | `DOC29` | note | Shown to a domain owner releasing a new version: a held blueprint uses, as a word, an alias the new version introduces. |

**Proposals**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `proposal-open` | `DOC30` | note | An item of a for block was proposed to its domain, and the owner has not decided yet. |
| `proposal-declined` | `DOC31` | note | The domain's owner declined an item of a for block, with the reason when one was given. |
| `adopted-unreleased` | `DOC32` | note | The domain's owner adopted an item of a for block; no release of the domain carries it yet. |
| `adopted-released` | `DOC33` | note | An item of a for block was adopted by the domain's owner, and a release of the domain carries it; the message names its id there. |

**The review log**

| Rule | Id | Severity | What it means |
|---|---|---|---|
| `second-review-log` | `DOC34` | warning | A second `## Review log` heading is ordinary body text; only the first is the review log. |
| `log-text-unparsed` | `DOC35` | warning | Text in the review log is not an entry; it is kept as it is but takes no part in review. |
| `entry-edited` | `DOC36` | warning | An entry's id no longer matches its content: it was edited after it was written. |
| `entry-repeated` | `DOC37` | warning | The same entry appears more than once in the log. |
| `entry-too-large` | `DOC38` | blocking | An entry's body is larger than 64 KiB. |
| `entry-not-closed` | `DOC39` | blocking | An entry body opens a code fence and never closes it. |
| `entry-heading-level` | `DOC40` | warning | Headings inside an entry must be level 4 or deeper. |
| `comment-on-removed` | `DOC41` | warning | An entry is anchored to a section, trace step or invariant that is no longer in the body. |
| `comment-on-earlier-version` | `DOC42` | note | An entry was written against an earlier text of the body. |

