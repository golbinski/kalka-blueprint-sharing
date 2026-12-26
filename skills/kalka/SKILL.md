---
name: kalka
description: Write, check, review and implement kalka documents (Markdown plans and designs with goals, invariants, glossary and trace blocks, and domain documents). Use when a task mentions kalka, a blueprint, a trace block or a kalka domain document.
---

# kalka

kalka is a tool for reviewing implementation plans before the code is written. A plan, a *blueprint*, is one Markdown file. kalka takes meaning only from the frontmatter and from five kinds of fenced block: `goals`, `invariants`, `glossary`, `trace`, `walkthrough`. Prose is for people. kalka compares names and follows arrows, so the same file gives the same findings everywhere; whether the plan is right is for a person to judge. It does not track progress.

**After every edit to a kalka file, run `kalka check <file>` and fix the errors before you go on.** An error in a trace makes kalka skip the whole trace.

Three ways to use it: in a repository (`kalka check`, `kalka view`; no setup, review in pull requests), with an agent (`kalka context`, `kalka what-if`), and as a team (documents go encrypted from machine to machine; a rendezvous server only introduces them and stores nothing).

## The language

- A header line starts in column 0: `step B1: A member returns a copy`, or `lane business`.
- An attribute is indented by exactly two spaces: `next B2`. One value per line. To name several, repeat the keyword; only `ref`, `why` and `change` may appear once in an item.
- Four spaces continue the text above.
- Keywords are lower case, with no colon after them: `why because`, not `why: because`.
- No tabs, no comments inside a block, no Gherkin (`Given`), no YAML (`- id:`).
- Names start with a letter and use letters, digits, `-` and `_`, up to 32. Goals, invariants, steps, conditions and terms share one set of names in a document, so use a prefix per lane and block (`B1`, `C1`). A term may hold spaces.
- References: `N1` in the document, `parent#G1` in the plan above, `library.loans#L1` in a domain.
- Your own keywords start with `x-` and are ignored.

## Goals and invariants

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
````

- A goal is an outcome, not a step. Goals that no other goal realizes further are the acceptance criteria.
- A goal needs something that `realizes` it when the document has a trace or documents below it (`goal-unclaimed`).
- An invariant says what always holds. In a document with a trace, a step must `guards` it (`invariant-unguarded`).

## Trace

One process told at one to five levels, the most abstract `lane` first.

````markdown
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
  changes loan
  guards library.loans#L1
  ref gh:src/loans/returns.py#L30-L77
  next C2
step C2: Email the first member, once for each copy
  realizes B2
  requires returned
  guards N1
  ref gh:src/holds/notify.py#L9-L40
  next C3: the email bounces
step C3: Put the member on the desk's call list
  realizes B3
  ref gh:src/desk/calls.py#L12-L30
```
````

| Attribute | Says |
|---|---|
| `next X`, `next X: label` | what follows in the same lane; never a loop. Give every step but the last of a flow one. With several, label all of them (up to 40 characters) |
| `back X: label` | a loop or retry to this or an earlier step, and when |
| `realizes X` | the step in a lane above that this puts into effect; from the first lane, a goal |
| `ref gh:path#L1-L9` | the code; one per step. For a second place, split the step or link it in the prose |
| `guards I` | the invariant enforced here, own or a domain's |
| `requires c`, `ensures c: text`, `ends c` | a fact needed, made true, no longer true. Write its text once in the whole block, all lanes included; afterwards only the name. What a step ensures holds on every branch after it, until a step `ends` it |
| `changes term` | a glossary term this step modifies |
| `change new`, `modified`, `removed` | what a plan does to the step. Leave it out for code as it is |
| `why text` | the reason; needed on a lower step that realizes nothing |

- Each lane tells the *same* process. Describe the code as it is, with the retries, guards and clean-up nobody asked for. Do not leave a step out, or add a false `realizes`, to make the lanes match.
- Step text up to 100 characters. Aim for 20 steps a block, 40 at most. Separate flows go in separate blocks, each under its own heading; comments attach to heading and step.
- Keep a name when its text changes; never reuse a deleted name.

## Walkthrough

A `walkthrough` block tells one way through a trace as a story for people. Each `stop W1: text` has `says` (the story), `shows` (a step, goal or invariant; repeat it), `how` (a sentence beside the code) and `without` (a step taken away, to show what then goes wrong). It claims nothing. When you change a step that a stop names, read that stop again. Write one only when the user asks; the `kalka-walkthrough` skill says how.

## A whole plan

One file, `notice-bounces.md`, in a repository. A plan needs no other keys than these, and `repo` and `base_sha` only for its code references.

`````markdown
---
kalka_kind: blueprint
kalka_parent:
  - library.loans
  - library.members
repo: example/library
base_sha: 3f9c2a1
---

# Call members whose notice bounces

A notice that cannot be delivered is only logged today, and the copy waits for nobody.

## Scope

`src/holds/notify.py` and the desk's call list. Changing the member's address is a plan of its own.

## Goals

```goals
goal G1: The desk calls a member whose notice bounced the next morning
```

## Rules

```invariants
invariant N1: A member is on the call list once for each copy kept for them
  why two calls about one copy waste the desk's morning
```

## Plan

```trace
lane business

step B1: The notice to a member bounces
  ensures bounced: the member has not been told
  next B2
step B2: The desk calls the member
  requires bounced
  realizes G1

lane code

step C1: Read the bounce from the mail provider
  realizes B1
  ensures bounced
  next C2
  ref gh:src/holds/notify.py#L9-L40
  change modified
step C2: Put the member on the call list
  realizes B2
  requires bounced
  guards N1
  change new
```

## Operations

- Failure: the call list stays empty. Watch the number of bounces against the number of calls.
- Rollback: switch off `call-list`. Nothing is migrated.
`````

## Domain documents

Words and rules shared by several plans. No code references.

````markdown
---
kalka_kind: domain
kalka_domain: library.loans
kalka_parent: library
---

# Loans

```glossary
term loan: One copy lent to one member, until it is returned
  form loans
  alias borrowing
  see member
```

```invariants
invariant L1: A copy is on at most one loan at a time
```
````

- `form` is another form of the word, `alias` a word to avoid (each use is a warning), `see` a related term.
- The root of a domain tree, here `library`, has no `kalka_parent`. A subdomain's name starts with its parent's. It adds words and rules and never redefines one.
- A blueprint names the domains it rests on: `kalka_parent: library.loans`, or a list. Naming a subdomain brings in its parents.
- **In a repository** a domain has no version, team or owner and is named by its name alone. **In a team** it is released in numbered versions and pinned: `kalka_parent: lending/library.loans@v2`.
- To change a domain from a plan, start an `invariants` or `glossary` block with `for library.loans`; an item with an existing name changes it, a new name adds, `retires L1` removes. The domain's owner adopts or declines when the plan is approved.

## Several documents

An epic holds goals and invariants and has a `kalka_id` (a version 4 UUID). A story names it, `kalka_parent: <that id>`, takes its domains and names none of its own, and writes `realizes parent#G1`, `guards parent#N1`. A folder of plans that only share domains needs no epic.

## Code references

`gh:<path>#L<from>-L<to>`, in a `ref` or a Markdown link `[handler](gh:src/a.py#L1-L9)`. The frontmatter says where:

```yaml
repo: owner/name
base_sha: 3f9c2a1
```

Leave `base_sha` out when there is no commit to name.

## Describing a system that exists

Use the same documents. Goals say what the system does for its users, invariants what its code really keeps, and the trace has no `change` lines. Check every invariant against the code; one that holds only sometimes is not an invariant. Put weaknesses and surprises in prose under a heading of their own. A trace shows order, not time: say in prose when a step runs in the background.

## Checking

`kalka check <file or folder> [--domain <folder>] [--json]`. Exit code 0 clean, 1 errors, 2 warnings only. Each diagnostic has a name and an id: `SYNTAX` (how a block is written), `MODEL` (whether it holds together), `DOC` (frontmatter, versions, log). `blocking` and `error`: fix. `warning`: fix or say why it stays. `unchecked`: something is not here, point `--domain` at it. `note`: for information. `kalka check --explain <name>` explains any of them. A trace with an error is not read at all.

**Divergences** are not diagnostics. They say how the lanes differ. Read each as a question; if it is true, leave it and let the text or `why` explain it.

- `unrealized`: nothing below does this step. `implementation-only`: a lower step serves none above.
- `dropped`: a promise (`ensures`) that no lower step keeps. `unestablished`: a `requires` that some route does not make true.
- `unguarded-change`: a step changes a term an invariant mentions and does not guard it.
- `merged`, `scattered`, `reordered`, `skipped`: the work is split or ordered another way.
- `partly-reached`: a route ends without any goal. Often right, as when nobody is waiting.

`kalka what-if <file>` lists, for each step, what the plan says and four questions: what if it is `missing`, `unwanted` or runs twice, `mistimed`, or stops `halfway`? Write down only answers that change the plan.

## Working on a plan

1. `kalka context <file>`: the goals above, the invariants that bind it, the terms, what is missing. `--term <word>` for one term.
2. In a team, only the owner (`kalka_owner`) edits the body and releases (`kalka release`) and approves (`kalka approve`). Everyone else writes entries: `kalka comment <file> --anchor <heading-slug>#<name> -m "…"`, and `--kind deviation` when the code departed from the plan.
3. The `## Review log` is signed and append-only. Never edit it, nor the `kalka_` keys kalka wrote.
4. Work outside the scope becomes a *seed*: `kalka seed <file> --title "…"`.

Useful prose sections: *Scope*, *Critical sections* (places that look wrong on purpose; do not clean them up), *Operations* (failure, what to watch, rollback).

A team starts with `kalka setup --email … --rendezvous … --folder …`, `kalka team create <name>`, `kalka team invite <email>`; the other side runs `kalka join <link>`; `kalka publish <file> --team <name>` shares a plan. `kalka view <folder>` shows a folder in the browser, read only.
