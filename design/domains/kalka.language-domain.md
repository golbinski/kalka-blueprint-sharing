---
kalka_kind: domain
kalka_domain: kalka.language
kalka_parent: kalka
---

# The kalka language

What a document says, and how kalka reads it. The full definition is [docs/language.md](../../docs/language.md), with the trace block in [docs/trace.md](../../docs/trace.md) and every rule in [docs/rules.md](../../docs/rules.md).

## Glossary

```glossary
term typed block: A fenced block whose info string names a kind kalka reads: goals, invariants, glossary, trace or walkthrough
  form typed blocks
  alias structured block

term prose: Everything in a document's body outside its typed blocks: rendered and linked, never read as a claim
  see typed block

term goal: An outcome a plan wants, at any level, from an epic's down to a concrete case
  form goals
  alias acceptance criterion
  alias acceptance criteria

term invariant: Something that must always hold, with why
  form invariants
  alias rule of the domain

term term: A word of a glossary, with its definition, forms and aliases
  form terms

term trace: One process at one or more levels, most abstract first, linked step to step and down to code
  form traces
  see lane

term lane: One level of a trace: business, then system, then code
  form lanes

term step: One item of a lane, which may realize a step above it, guard an invariant and point at code
  form steps

term walkthrough: One way through a trace, told as a story for people, stop by stop; it claims nothing
  form walkthroughs
  see stop

term stop: One item of a walkthrough: what happens, the step, goal or invariant it is about, and the steps the story takes away
  form stops

term condition: A named fact in a trace that one step ensures and another requires, compared by name only
  form conditions
  see step

term contract: What a step says it needs, makes true, makes untrue and modifies: its requires, ensures, ends and changes lines
  form contracts
  see condition

term divergence: A place where the levels of a trace, or its steps and their contracts, do not line up, computed from the block and never declared in it
  form divergences
  see trace

term what-if: Four fixed questions kalka asks of the steps of a trace, for a person or an agent to answer; no check

term reference: A name of an item, bare in its own document or qualified with parent# or a domain
  form references

term plan node: A blueprint that has blueprints below it, which name it in kalka_parent
  form plan nodes
  alias epic
  alias epics

term domain node: One domain document, a node of a domain tree
  form domain nodes

term domain path: The domain nodes a document rests on, from the ones it pins up to the root
  form domain paths

term knowledge path: Every domain node and plan node above a document, whose words and invariants it may use
  form knowledge paths
  see domain path

term for block: An invariants or glossary block whose first line names a domain node, saying what a plan does to it
  form for blocks

term claimed: Said of a goal that a goal or a step realizes
  see unclaimed

term unclaimed: Said of a goal nothing realizes

term diagnostic: One problem or fact the checker reports, at a line of a document, under a rule
  form diagnostics
  see divergence

term rule: One check of the checker, known by its name, with an id that never changes meaning and a severity
  form rules

term severity: How much a diagnostic asks of you: blocking, error, warning, unchecked or note
  form severities
```

## Invariants

```invariants
invariant prose-is-not-coverage: Only the attributes of typed blocks claim, guard or realize; a reference in prose only links
  why a sentence cannot be checked, and a claim nobody can check is not one

invariant one-name: A name means one thing in a document: goals, invariants, steps, conditions, stops and terms share one set of names

invariant story-claims-nothing: A walkthrough changes no other finding about its document
  why it explains the plan, and an explanation must not be able to make a plan look complete

invariant computed-states: Claimed, unclaimed and every other state of an item are computed from what is written, never written down
  why a written state goes stale the day after it is written

invariant fix-named: Every diagnostic names its rule, with the id behind it, and says what to write instead

invariant grows-by-adding: A keyword a reader does not know is skipped with a warning, so a newer document still reads
  why plans outlive the kalka they were written with

invariant same-answer: The same files give the same checker output on every machine, with no network and no plugin
  why an agent and a reviewer must see the same problems

invariant not-read-is-said: What kalka did not read, it says it did not read; it never says there is none
  why a reader who is told "none" stops looking
```
