# Writing blueprints

A *blueprint* is one Markdown file describing an implementation plan. People and agents write it with their own tools; kalka passes it between teammates for review and collects their comments in a `## Review log` at the end of the file.

This page describes what a blueprint useful to people and agents usually contains, and why. An agent gets the same in short from the agent guide ([agents.md](agents.md)). It is advice, not a template you must fill: a short plan for a small change may need two of these parts, and kalka accepts any Markdown. kalka takes meaning only from the frontmatter and from typed blocks (`goals`, `invariants`, `glossary`, `trace`), all written in one line-oriented language. Prose is for people: kalka renders it and links the words and references in it, and never reads it as a claim that something is covered or done. The examples come from an invented lending library.

## Rules for agents working on a blueprint

- **The body belongs to the owner.** The frontmatter `kalka_owner:` names them. If you are not acting for the owner, do not edit the body: add a comment instead (`kalka comment`).
- **Never edit the review log by hand.** Entries are signed and hashed; an edited entry becomes invalid. Add entries with `kalka comment <file> --anchor <slug> -m "<text>"`; for a goal, an invariant or a step the anchor is `<slug>#<name>`.
- **Leave unknown frontmatter alone.** Keys you do not understand belong to someone's pipeline.
- **Stay inside the scope.** Work that does not fit becomes a seed, not a larger change (see "When to split off a seed").
- **Do not "clean up" critical sections.** They look wrong on purpose. Read their reasoning first and ask a human.
- **Names are names.** Comments attach to the names of goals, invariants and steps. Keep a name when you change its text; give a new thing a new name. A name reused for something else reads as a change of the old one.
- **Start from the context.** `kalka context <file>` prints what the document's work needs: the parent goals it realizes and the goals above them, every invariant that binds it, the domain terms it uses, how current each document is, and what is missing ("not here", who else claims a goal, which goals nothing claims). It leaves out the document's own text: read the document itself. Terms and other goals it left out are named on one line.
- **Ask, do not guess.** For a term the context names but does not define, run `kalka context <file> --term <name>`; `--full` prints everything on the paths. A gap the context names ("not here", "not looked for") is a gap: do not fill it with an assumption.
- **When the code and the context disagree,** do not quietly follow either. Domain terms and invariants are binding at the pinned versions; an approved blueprint describes the intended change as of its approval, and the code may have moved since. Record a deviation (`kalka comment <file> --kind deviation --anchor <slug> -m "<what differs>"`) or ask a human.

## What the plan rests on

Name the domain nodes the plan is written against in the frontmatter, and the issue it answers:

```yaml
kalka_parent: team-lending/library.reservations@v1
kalka_issue: jira:DEV-123
```

That is a plan in a team. In a repository a domain has no team and no version: the plan names it alone, `kalka_parent: library.reservations`, and reads it as it is in the same commit.

A top-level blueprint names the domains it rests on in `kalka_parent`; a story names only its epic's `kalka_id` there and takes the epic's domains (naming its own is `story-names-domains`, DOC20). One pin is enough: the domain node names its parent's version, so the plan rests on the whole path from the root domain (`library@v2`) to the node. Write the plan in the glossary's terms. Where the domain lists a word as an alias ("book" for "copy"), use the term: `kalka check` warns about each alias it finds, with the term to write instead (`alias-used`, MODEL16).

The part of `kalka_issue` before the colon picks the tracker's plugin (`jira:` for Jira); the rest is the issue's key. One issue per blueprint. kalka shows each reader the issue's title and status through their own plugin and credentials, and never writes them into the file. Once a version is released, the owner can export it to that issue (`kalka export`), which attaches the file and records an `exported` entry; do not write those yourself. `kalka check` warns about a malformed key (`issue-invalid`, DOC13).

*Why agents benefit:* the domain documents define the team's words (what a "hold" is, when a copy counts as "returned"). An agent that reads the right versions uses the same names and respects the same invariants as the rest of the code. When a newer version changes or retires an item the plan uses, kalka lists each one with its text before and after (`domain-newer`, DOC26), so the plan's author can decide whether it matters.

## The sections

Use these headings (any level) so that people and agents find them. Each one says why it helps an agent. None is required, and kalka does not look for them.

### Scope

The bounded contexts, modules and interfaces the change is expected to touch, and anything it must not touch.

> Touches the `loans` module and a new `holds` module. Does not change the catalogue or the members' web page.

*Why agents benefit:* an explicit boundary lets an agent tell "part of this plan" from "a new idea". When the work turns out to need more, the agent stops and proposes a seed instead of quietly growing the change, which keeps the review the reviewers agreed to.

### Critical sections

Places where the design deliberately departs from the clean model, for example for performance, compatibility or an external constraint, with the reasoning.

> The queue length is kept on the title row. Counting reservations on every return was too slow at the busiest branch (p99 above the desk's 200 ms budget). Keep the two in sync in the same transaction; do not replace the counter with a count.

*Why agents benefit:* agents are trained to remove duplication and restore the "proper" design. Here that would reintroduce the problem the design avoids. Naming these places, and requiring human review there, prevents a well-meant cleanup from undoing a decision.

### Operations

How the change fails in production, what to watch, and how to roll it back.

> - Failure: returns stop creating holds. Watch `holds_created` per hour; alert below 50 % of the same hour last week.
> - Rollback: switch off the `holds-on-return` flag. The migration is additive, so no schema rollback is needed.

*Why agents benefit:* an agent implementing the plan adds the metrics, logs and flags operations will need, instead of leaving them for later. A reviewer can check that the rollback really works without the author present.

### Deviation log

Where the implementation departed from the plan as written. This is not a section in the body: it is the set of `deviation` entries in the review log, which kalka keeps in order and never loses.

Record a deviation as soon as it happens:

```sh
kalka comment plan.md --anchor scope --kind deviation \
  -m "Also changed the renewal endpoint: it ignored open reservations."
```

*Why agents benefit:* the plan stays the agreed reference, and the log says what changed and why. The next agent, or the reviewer, sees both, instead of a plan silently rewritten to match the code.

## Goals

Plans can form a tree. A *plan node* (an epic, say) holds goals and invariants; the blueprints below it hold goals of their own and are what gets implemented. kalka has no level names: one edge, `kalka_parent`, any depth, and one kind of goal at every level. All of it is optional, and a single blueprint may hold goals, invariants and a trace together.

A child names its parent by the parent's `kalka_id`:

```yaml
kalka_parent: 8d1c0f2a-4b7e-4c39-9a51-2e6f0b3d7c11
```

A plan node declares its goals in the domain's business language:

````markdown
```goals
goal G1: The queue head learns that a copy is waiting for them
goal G2: A held copy is not lent to anyone else
```
````

**Leaf goals are the acceptance criteria.** A goal nothing below realizes is where acceptance is said: one concrete case per goal, written as the outcome that is true when it is done. Leave the steps (given, when, then) to the test. A story's goals name the goal they serve with `realizes`:

````markdown
```goals
goal AC1: When a copy whose title has two open reservations is returned,
    the queue head gets one email and the second member gets nothing
  realizes parent#G1
goal AC2: A copy returned with no open reservation goes back on the shelf
  realizes parent#G2
```
````

- A goal realizes a goal of its own document (`realizes G1`) or of a plan node above (`realizes parent#G1`: the nearest plan node above with a goal of that name). It may name several. A goal that leads back to itself is an error (`goal-cycle`, MODEL35).
- A goal's state is computed, never written: *claimed* (a goal or a trace step realizes it) or *unclaimed*. kalka cannot tell whether anything is implemented or tested, and never says so; the tracker, git and CI do.
- An unclaimed goal is a warning (`goal-unclaimed`, MODEL36) only where something is meant to realize it: the document has documents below it, or a trace. In a document with neither, the goals are the acceptance level, and need nothing below them.
- A team document also has an approval state, computed from its review log: *draft*, *approved vN* or *changed since approved vN*. The owner approves with `kalka approve <file>`; never write it by hand.
- In a trace, a step of the first lane may name the goal it reaches with `realizes AC1`. One chain then runs from the epic's goal through the goals below it and the steps to code with a `ref`.

*Why agents benefit:* the goals above a blueprint say why it exists, and its leaf goals say when it is done. An agent that reads `kalka context` before starting works toward the epic's goals instead of only the words of one story, sees which sibling story already claims a goal, and a reviewer sees at once which goal nothing claims yet.

## Invariants

What must always hold, in an `invariants` block. Write them while planning, not while reviewing.

````markdown
```invariants
invariant N1: A copy on hold is never put back on the shelf
  why the queue head would lose it

invariant N2: A member who cancels a reservation while a hold is created gets no email
```
````

- `invariant <name>: <statement>`: one sentence saying what holds, not what the code does or how it is tested. `why` says why it must hold.
- The plan answers for its own invariants, for the ones its trace steps `guards` (a domain's as `<domain>#<name>`, a plan node's above as `parent#<name>`), and for its `for` items. Do not list other invariants it only touches.
- In a trace, the step that keeps an invariant true names it with `guards`, in the lowest lane that shows it. With a trace, an own invariant no step guards is a gap (`invariant-unguarded`, MODEL37). How an invariant is tested belongs in the tests.
- Inherited invariants (from the plan nodes above) may not be loosened or removed: do not give an invariant of your own the name of an inherited one (`inherited-item-redefined`, MODEL18).

*Why agents benefit:* an agent cannot know which properties matter most to the team. Invariants written up front become the tests the agent writes first, and tell the reviewer where to spend their attention instead of rereading everything.

**What the plan does to a domain.** The plan's own invariants and terms hold for its work and end with it. To change a domain, write a block whose first line is `for <domain node>`, and name items as the node names its own: an item with a name the node has changes it, any other is new, and `retires` removes one, an invariant by its name, a term by its name.

````markdown
```invariants
for library.loans

invariant N1: Online and desk renewals give the same due date
invariant L3: A loan is renewed at most three times
retires L5
```
````

`kalka check` labels each item with what it does to the node at the pinned version (`for-item-effect`, MODEL40): new, changes it (with the text it has now), or retires it (with the text it removes). Read the labels: a name you meant as new that the node already has is a change. `retires` outside a `for` block is an error (`retires-without-for`, SYNTAX26). Approving the blueprint proposes the items to the node's owner, who adopts or declines each; `proposal-open` (DOC30)–`proposal-declined` (DOC31) say what became of each item. Once it is released, reference it in the domain rather than copying it. A `for` block may name a new child of a node on the path, `for library.renewals`: approving asks the owners of the team it would live in to found it.

## The kalka language

Every typed block is written in one line-oriented language, readable as plain text:

- A header line starts in column 0: an item `<keyword> <name>: <text>` (`step B1: A member returns a copy`), or a section `<keyword> <text>` (`lane business`).
- An attribute line is indented by exactly two spaces: `<keyword> <value>`. There is no third level.
- A line indented by four spaces continues the text above it, joined with one space. A list is a repeated keyword (`alias patron`, then `alias reader`); there is no `and`.
- Keywords are lower case, singular and whole words (`goal`, `realizes`), and come only at the start of a line. Never put a colon after a keyword: `why because`, not `why: because`.
- Free text may hold commas, colons and quotes; nothing needs escaping or quoting.
- Names (`goal`, `invariant`, `step`) start with a letter and use letters, digits, `-` and `_`, at most 32 characters. A `term` may hold spaces and ends at the first `: `. Goals, invariants, steps, stops and terms share one set of names in a document (`name-used-twice`, MODEL01).
- References: `<name>` within the document, `parent#<name>` for the nearest plan node above with that name, `<domain>#<name>` for a domain node (`library.reservations#R1`). Every reference, in a block or in prose, shows the item's text, where it comes from and its state on hover, and goes there on a click.
- No tabs and no comments: say it in the prose around the block. A keyword of your own starts with `x-` and is ignored.
- The fence names the block and nothing else: `goals`, not `goals v2`.
- Do not drift into familiar formats: no `Scenario:` or `Given` (Gherkin), no `- id:` or `lanes:` (YAML). `kalka check` reports them with the form to write (`foreign-format`, SYNTAX01).

## Trace blocks

A trace block shows one process at one or more levels (lanes), most abstract first, and links the levels. kalka draws it and, with two lanes or more, lists where the levels differ. Write one when a plan describes a pipeline or algorithm in words and the reader needs to find it in the code.

*Why agents benefit:* the next agent finds the code for each step of the plan without searching, and the reviewer sees at once which code steps the plan never mentioned.

````markdown
```trace
lane business

step B1: A member returns a copy at the desk
  next B2
step B2: The queue head is told the copy waits for them
  realizes AC1

lane code

step C1: Record the return
  next C2
  realizes B1
  ref gh:src/loans/returns.py#L30-L77
step C2: Send the hold email
  realizes B2
  ref gh:src/holds/notify.py#L9-L40
```
````

**Format**

- Fence the block as `trace`.
- A `lane <name>` line opens each lane, most abstract first; the steps of a lane follow it, in the order things happen. One lane is enough when there is one level to show.
- `step <name>: <text>` is one step; its attributes are indented below it: `next`, `back`, `realizes`, `ref`, `guards`, `requires`, `ensures`, `ends`, `changes`, `why`, `change`. Do not invent other keywords; one of your own must start with `x-`.

**Content**

- Each lane describes the *same* process. The top lane is how a user or the business would tell it; the bottom lane is what the code does. Add a middle lane only if the reader needs it.
- The step's text is one short line saying what happens. Keep it under 100 characters.
- Describe the code as it is, including the steps nobody asked for: guards, retries, caches, batching, clean-up. Do not leave a code step out to make the lanes match, and do not add `realizes` to a step that implements nothing above it. The differences are what the reviewer needs.
- A step that realizes nothing gets a `why`.
- Every step in the bottom lane gets a `ref` to the lines it describes, unless it is `change new`. A reference no plugin could resolve is listed as *unresolved*. The frontmatter says where a `gh:` reference points, `repo: example/library` and `base_sha: 3f9c2a1`, the commit the plan was written against. Without `repo` it does not resolve; without `base_sha` it shows the default branch, with a warning.
- A trace shows order, not time. Where a step runs in the background, link the steps with `next` as usual and say in the prose that nobody waits for it.
- `next` names what follows in the same lane, one per line. For a branch, add a label after `: ` saying when each edge is taken:

  ```text
    next C3: queue not empty
    next C5: queue empty
  ```

- A loop or retry is a `back` on the step where the flow returns, with a label saying when: `back C1: while pages remain`. `next` must never lead back to an earlier step. What a step needs must hold every time round: where the loop ends a condition, a step in it makes it true again, or the loop returns to the step that does.
- `realizes` names steps in lanes above. In three lanes, link each step to the lane directly above where you can; do not also link it to the top lane.
- A step of the top lane that reaches a goal names it with `realizes`.
- A step that keeps an invariant true names it with `guards`: the document's own by name, a plan node's above as `parent#<name>`, a domain's as `<domain>#<name>`. Put it on the step where the property is enforced, in the lowest lane that shows it.
- When a step relies on what an earlier one did, name the fact: `ensures returned: the loan is closed` on the step that makes it true, `requires returned` on the one that needs it. Write the text once. Use the same name in a lower lane for the step that provides it. kalka then lists a fact not established on every route (*unestablished*), with one route on which it is not true, and a promise no lower step keeps (*dropped*). Leave out facts nobody relies on. Where a step makes a fact untrue, such as a hold that expires, write `ends held` on it: a later step that still needs the fact is then listed too. kalka does not notice an end you leave out. `kalka check`, `kalka context` and the app name a finding by its class (`unestablished`, `dropped`, `unguarded-change`, `partly-reached`) and use the keywords as you wrote them, so search the file for the word you see. A route in a finding, `H1 → H2 → back H1`, is one example of where the problem happens: follow it step by step. There may be other routes with the same problem, so check again after a fix.
- A step that modifies something the glossary names says so, `changes loan`. kalka lists the invariants that mention it and that the step does not guard (*unguarded-change*): add `guards` for each one the step must keep.
- When the trace describes a plan, mark what the plan does: `change new`, `change modified` or `change removed`. Leave unchanged steps unmarked. Keep removed steps in the flow where they are today.
- Aim for 20 steps or fewer in a block; 40 is the limit. For a larger process, put an overview block under one heading and one block per phase under its own heading, and repeat the last step of a phase as the first step of the next.

**Names**

Reviewers' comments are attached to step names. When you change an existing trace:

- read the existing block first and keep the name of every step that is still the same step, even if its text changes or it moves;
- give a new step a name not used in the document; do not renumber the others to make room;
- do not give a deleted step's name to a different step: a comment on the old one would read as a comment on the new;
- use a different prefix per lane and per block (`B1…`, `C1…`): steps and conditions share the document's one set of names.

**Check**

Run `kalka check <file> --json` after writing. Fix every error (the block is shown as plain code until you do) and read every warning. Then read the divergence list: each item should be something true about the code. If one is an artefact of how you wrote the trace, fix the trace; if it is real, leave it, and make sure the step's `why` explains it.

Renaming the heading above a block detaches the comments on its steps, as it does for comments on a section.

## Describing a system that exists

The same documents describe a system as it is: [Describe an existing system](guide/existing-system.md).

## Domain documents

A domain document (`kalka_kind: domain`) holds a team's shared language and what must always hold. Blueprints rest on one released version of it, named in their `kalka_parent: <team>/<domain>@v<N>`, and kalka links their text against that version. In a repository there are no released versions, teams or owners: `kalka_parent: <domain>` names the domain as it is in the same commit, for a blueprint and for a subdomain, and a change to it is reviewed in a pull request. A domain document says what holds, in the domain's words; it points at no code (a step `ref` in it is `ref-in-domain`, SYNTAX19). Code references belong to the blueprints, which pin the commit they were written against.

**The domain tree.** Domains form a tree: a root domain, its subdomains, theirs and so on. The tree may span teams: a product team's subdomain can pin a domain team's node, `kalka_parent: platform/library@v2`. Where nodes of two teams on your paths share a name, write references with the team, `platform/library#L1` (`domain-needs-team`, MODEL11). A name is a path, `library.reservations`, and starts with its parent's name. A subdomain pins its parent's version:

```yaml
kalka_kind: domain
kalka_domain: library.reservations
kalka_parent: team-lending/library@v2
```

A subdomain's text is linked against its whole path, so it writes in its parent's words. A new parent version bumps nothing below it: the subdomain shows "newer parent" (`parent-domain-newer`, DOC25) until its owner moves the pin. A subdomain only adds words and invariants; redefining an inherited term is an error (`term-redefined`, MODEL17). To narrow an inherited term, write an invariant that says so in the inherited words; the term's hover lists the invariants that mention it:

````markdown
```invariants
invariant R2: A loan of a copy whose title has open reservations cannot be renewed
  why renewing would keep the queue waiting indefinitely
```
````

When two branches need different meanings of one word, use two terms, or move the term down into each branch. A top-level blueprint may name several domain nodes, as a list `kalka_parent: [team-lending/library.reservations@v1, team-lending/library.fines@v1]`; where two of them define a word differently, write it qualified, `library.reservations#hold` (`word-ambiguous`, MODEL15).

**Glossary.** Define the terms in one or more `glossary` blocks:

````markdown
```glossary
term copy: One physical item of a title that can be lent
  form copies
  alias item
  alias book

term queue head: The member whose reservation is first in the queue
  see queue
  see member
```
````

- `term <word>: <definition>`: the word the team uses, and one sentence a reader sees on hover. `form` lines are other forms of the same word (plurals); `alias` lines are words people also use that the plan should not (each use is a warning). `see` names related terms of the same glossary or of a domain above it.
- A word names one entry: the same term, form or alias in two entries is an error.
- Matching ignores case and works on whole words; a term interrupted by markup does not match. Code, link targets and the frontmatter are never matched.
- To rename a term, write the new term in a `for` block, give the old word as an `alias` if people should stop using it, and `retires` the old term.

**A plan's own words.** A blueprint may define its own words in a `glossary` block. kalka links and checks the plan against them together with its domain path's; they only add, so redefining a word of the path is an error (`term-redefined`, MODEL17). To change or add a domain word, write it in a `for <domain node>` block, as for invariants.

**Invariants.** List them in an `invariants` block, as in a plan but without `for` or `retires`. Blueprints reference them as `<domain>#<name>`. When the owner releases a version that changes or retires an invariant or adds an alias, kalka lists the held blueprints that rely on it.

## When to split off a seed

A *seed* is a small document (`kalka_kind: seed`) holding an idea split off from a team document that is growing. Split one off when:

- the work needs a module outside the plan's scope;
- a deviation turns out to be a feature of its own;
- a reviewer's comment raises something worth doing, but not now.

In kalka, "Create seed" on a deviation entry, or `kalka seed <file> --from <entry id> --title "<title>"`, writes the seed with its problem and why it was split off, and records a `budded` entry in the document it came from: that entry is the link between the two. The seed waits in the team's pre-backlog until its owner promotes it.

## Ask what if

`kalka check` cannot notice what the plan forgot. To find that, ask the [four questions](what-if.md#1-the-questions) of every step.

*Why agents benefit:* a plan tells what should happen, and an agent builds what the plan tells. A failure nobody asked about is found after the code is written. Fixed questions find more of them than looking for problems in general, and an agent does not tire of asking.

**When.** After the trace is written and `kalka check` is clean, and again when you review someone else's plan. Leave it out for a small change without a trace.

**How.** Run `kalka what-if <file>`. It lists the steps to ask about, with what the plan already says about each. Go through every step and every question, and decide between:

- *Nothing happens, or the plan covers it.* Write nothing.
- *It matters.* Put the answer where it belongs, using the table below.
- *You cannot tell.* Ask, with a comment on the step.

| The answer is | Write |
|---|---|
| this must never happen | an `invariant` with its `why`, and `guards` on the step that prevents it |
| the plan must handle it | a step, reached by a `next` or `back` with a label saying when |
| this outcome is part of being done | a goal |
| we notice it and repair it | a line under *Operations* |
| we accept it | a line in the text, saying why |
| it is worth doing, but not now | a seed |

**Rules**

- Do not copy the questions, or a list of all your answers, into the plan. Only what changes the plan goes in. A plan that comes out unchanged is a good result.
- Do not invent rare disasters to have something to report. Name what would happen to whom.
- If you do not own the plan, do not edit it: comment on the step.
- A fresh agent that did not write the plan sees more than the one that did. Agents still share blind spots, so "no answers" does not prove the plan complete.

**A comment on a step** is anchored with the heading's slug and the step's name:

```sh
kalka comment plan.md --anchor 'plan#C2' \
  -m "What if missing: the email bounces, and nobody calls the member?"
```

**Example.** This plan has no findings:

````markdown
```goals
goal G1: The first member in the queue knows that a copy is kept for them
```

```trace
lane business

step B1: A member returns a copy
  ensures returned: the loan is closed
  next B2
step B2: The first member in the queue gets a notice
  requires returned
  realizes G1

lane code

step C1: Close the loan
  realizes B1
  ensures returned
  next C2
  change new
step C2: Email the first member in the queue
  realizes B2
  requires returned
  change new
```
````

Two questions about `C2` matter. *missing*: the email bounces and the member never hears. *unwanted*: the job runs again and the member gets a second email. The other answers change nothing. The plan becomes:

````markdown
```goals
goal G1: The first member in the queue knows that a copy is kept for them
goal AC1: When a notice cannot be delivered, the desk calls the member the next morning
  realizes G1
```

```invariants
invariant N1: A member gets one notice for each copy kept for them
  why a second one sends them to the desk for nothing
```

```trace
lane business

step B1: A member returns a copy
  ensures returned: the loan is closed
  next B2
step B2: The first member in the queue gets a notice
  requires returned
  realizes G1
  next B3: the notice is not delivered
step B3: The desk calls the member
  realizes AC1

lane code

step C1: Close the loan
  realizes B1
  ensures returned
  next C2
  change new
step C2: Email the first member in the queue, once for each copy
  realizes B2
  requires returned
  guards N1
  next C3: the email bounces
  change new
step C3: Put the member on the desk's call list
  realizes B3
  change new
```
````

## Check before handing over

Run `kalka check --json <file>` before you hand a blueprint over, and again after every change:

```sh
kalka check --json plan.md
```

Each diagnostic has the name of its rule and its id, a severity, a line and a message saying what to write instead; some carry a `fix` with the replacement text. The severity says what to do:

- `blocking` and `error`: fix it.
- `warning`: fix it, or make sure the plan says why it stays.
- `unchecked`: a rule could not run; point `--domain` at what the message names.
- `note`: nothing; it tells you something about the document, such as what became of an item you proposed.

`kalka check --explain <name or id>` says what a rule or a class of divergence means and why it exists. kalka never rewrites the file for you.

The exit code is 0 when there is nothing to fix, 1 for blocking diagnostics or errors, 2 for warnings only. kalka check reads the domain versions and plan nodes it needs from the files it is given and from the local kalka folder; when they are elsewhere, point `--domain` at a document or a folder. A domain version that is not there is reported once (`domain-not-here`, DOC24), and the rules that need it are not run.

Every rule is listed in [rules.md](rules.md).

## A skeleton

````markdown
---
kalka_owner: dana@example.org
kalka_parent: 8d1c0f2a-4b7e-4c39-9a51-2e6f0b3d7c11
kalka_issue: jira:DEV-123
---

# Return creates a hold

## Context
## Scope
## Goals

```goals
goal AC1: …
  realizes parent#G1
```

## Plan

```invariants
invariant N1: …
```

## Critical sections
## Operations
````

A story under an epic names the epic in `kalka_parent`, as here; a top-level blueprint names its domain pins there instead. The review log is added by kalka when the first comment arrives.
