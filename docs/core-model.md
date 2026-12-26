# The core model

This document writes kalka's business language and document graph down as one formal model: sets of things, relations between them, and every rule as a condition over those. It is for people who change kalka's rules, and for tools that check them.

**It is informative.** [trace.md](trace.md) defines traces and contracts, and [language.md](language.md), [documents.md](documents.md) and [rules.md](rules.md) define the rest. Sections 5 and 6 say in formulas what trace.md says in words, and the program is tested against them (section 8, K4). Where the two differ, trace.md is right, and section 9 lists the difference until this model follows.

You can read it without the formulas. Each one is followed by a sentence, marked *In words*, that says the same.

What is left out: the peer-to-peer protocol, signatures, the review log, transfers and plugins; releases and approval have a model of their own, [release-model.md](release-model.md). The model also never looks inside a text. A step's text, a definition or a statement is a value with no parts; the one thing taken from texts is which glossary words occur in which text, as the matcher finds them.

## 1. Notation

First-order logic over relations, written as in Alloy.

| Written | Means |
|---|---|
| `sig A { r: set B }` | A set `A`, and a relation `r` from each `A` to any number of `B`. `one`, `lone` and `some` mean exactly one, at most one, at least one. |
| `a.r` | Everything `r` leads to from `a`. |
| `~r` | `r` backwards. |
| `^r`, `*r` | One or more steps along `r`; zero or more steps. |
| `+ & -` | Union, intersection, difference. |
| `S <: r` | `r`, only from members of `S`. |
| `in`, `no`, `some`, `#` | Is a subset of; there is none; there is at least one; how many. |
| `{ x: A \| … }` | The members of `A` for which the condition holds. |

**Errors are facts, the rest are sets.** A rule of severity error says what a valid structure never has, so it is written as a fact that holds of every valid one. Warnings, notes and divergences do not exclude anything: each is a set computed from a valid structure, and it is reported when the set is not empty.

**Written references.** An author writes a name; kalka finds what it names. Relations below hold what was found. A name that finds nothing is an error of its own (`unknown-step`, `unknown-invariant`, `parent-reference-without-parent`, `unknown-goal`), so in a valid structure every written name has its target.

**What is held.** A reader may not have every document. `held` is the set of documents this reader has. Everything in layers 1 to 3 is stated as if all documents named were held; the rules that report one missing are in the table as reader-dependent.

## 2. Layer 0: names

```text
sig Team, Text {}
sig Id {}                                   -- an id, compared exactly
sig Word { }                                -- a word or phrase, compared without case
sig DomainName { up: lone DomainName }      -- the name with its last segment dropped
sig Node { team: one Team, name: one DomainName }

fact { no n: DomainName | n in n.^up
       all disj a, b: Node | a.team != b.team or a.name != b.name }
fun word[i: Id]: one Word                   -- the id read without case
```

*In words:* a domain name such as `library.loans` has a name above it, `library`, and following names upwards ends. A domain node is a team and a name, so two teams may each have a `library`. Ids are compared letter for letter, glossary words without regard to case.

## 3. Layer 1: the document graph

```text
abstract sig Holder {}                      -- whatever holds items
sig DomainVersion extends Holder {
  node: one Node,
  n:    one Int,                            -- kalka_version
  pin:  lone DomainVersion                  -- kalka_parent of a domain document
}
abstract sig Plan extends Holder { team: one Team }        -- a blueprint or a seed
sig TopPlan extends Plan { pins: set DomainVersion }       -- names domain versions, or none
sig Story   extends Plan { epic: one Plan }                -- names a plan node above
```

*In words:* a released domain document is one thing per version, because pins name versions. A plan either names the domain versions it rests on, or names one plan node above it, never both.

```text
fun domainPath[d: DomainVersion] = d.*pin
fun planAbove[p: Plan]           = p.^epic
fun rootPlan[p: Plan]            = p.*epic & TopPlan
fun domainPath[p: Plan]          = rootPlan[p].pins.*pin
fun newest[s: set DomainVersion] = { d: s | no e: s | e.node = d.node and e.n > d.n }
fun knowledge[p: Plan]           = newest[domainPath[p]] + planAbove[p] + p
fun knowledge[d: DomainVersion]  = domainPath[d]
```

*In words:* a domain version's path is itself and everything it pins, up to the root. A plan's domain path is that of the plan node at the top of its tree. What a document may use, its knowledge path, is its domain path, with a node reached at several versions at the newest only, the plan nodes above it, and itself.

**Facts.**

```text
all disj a, b: DomainVersion | a.node != b.node or a.n != b.n
parent_cycle_domain      no d: DomainVersion | d.node in d.^pin.node
parent_cycle_plan        no p: Plan | p in p.^epic
subdomain_name_mismatch  all d: DomainVersion | some d.pin implies d.pin.node.name in d.node.name.^up
two_parents              Story.epic is `one`                  -- by the signature
story_names_domains      Story has no `pins`                  -- by the signature
```

*In words:* following pins never comes back to the same node, at any version, and neither does following plan parents (`parent-cycle`). A subdomain's name continues its parent's name (`subdomain-name-mismatch`). A story has one parent (`two-parents`) and names no domains of its own (`story-names-domains`).

**Computed.**

```text
ancestor_versions_differ  { a, b: domainPath[p] | a.node = b.node and a.n != b.n }
parent_domain_newer       { d: DomainVersion | some e: held | e.node = d.pin.node and e.n > d.pin.n }
domain_needs_team         { r written with a bare name | #{ m: domainPath[p].node | m.name = r.name } > 1 }
```

*In words:* two paths of a plan reach one node at different versions (`ancestor-versions-differ`). A node pins an older version of its parent than the newest held (`parent-domain-newer`). A reference gives a domain's name without its team, and two nodes on the paths have that name (`domain-needs-team`).

## 4. Layer 2: items

```text
sig Term      { holder: one Holder, words: some Word, aliases: set Word,
                def: one Text, for: lone Node, see: set Word }
sig Invariant { holder: one Holder, id: one Id, stmt: one Text, for: lone Node,
                mentions: set Term }        -- by a word that is no alias; given by the matcher
sig Goal      { holder: one Plan, id: one Id, realizes: set Goal }
sig Retire    { holder: one Plan, target: one Node, item: one (Term + Invariant) }
sig Stop      { holder: one Holder, id: one Id }        -- of a walkthrough; it claims nothing (K18)
fact { all t: Term | t.aliases in t.words
       (Term + Invariant).for only on items of a Plan }
```

*In words:* a term is reached by one or more words, some of which are aliases the text should not use. `for` is the domain node whose block the item is written in; without it the item is the plan's own.

```text
fun visibleTerms[h: Holder]      = { t: Term      | t.holder in knowledge[h] }
fun visibleInvariants[h: Holder] = { i: Invariant | i.holder in knowledge[h] }
fun effective[p: Holder]         = visibleInvariants[p]
      - { i: Invariant | some r: Retire | r.holder in planAbove[p] + p and r.item = i }
      - { i: Invariant | some j: visibleInvariants[p] |
              j.holder in Plan and j.for = i.holder.node and j.id = i.id and j != i }
```

*In words:* a document sees the terms and invariants of everything on its knowledge path. For a plan, the *effective* ones leave out what the plan or a plan node above retires, and what one of them replaces in a `for` block.

**Facts.**

```text
word_used_twice           all disj s, t: Term | s.holder = t.holder implies no s.words & t.words
name_used_twice_item      within a holder, no two of Goal, Invariant, Step, Cond, Stop have one id,
                          and no id i of them has word[i] in some Term.words
                          (two steps of one block: name_used_twice_step)
term_redefined            all t: Term | no t.for implies
                            no s: visibleTerms[t.holder] - t | s.holder != t.holder and some s.words & t.words
                              and not repeats[t, s]
                            where repeats[t, s] = s.def = t.def and t.words in s.words and t.see in s.see
realizes_not_a_goal       Goal.realizes in Goal                -- by the signature
unknown_goal              all g: Goal | g.realizes.holder in g.holder + planAbove[g.holder]
                          and the same for the goals a step reaches, from the step's document
goal_cycle                no g: Goal | g in g.^(realizes & same holder)
inherited_item_redefined  all p: Plan | no { i, j: Invariant |
                            i.holder = p and j.holder in planAbove[p] and i.id = j.id and no i.for }
                          and no x of p, y of planAbove[p], each an item with a for or a Retire,
                            that are for one node and name one item
unknown_invariant         every written guards names a member of visibleInvariants[its document]
for_off_path              all n: Node | n is the for of some item or the target of some Retire of p implies
                            n in domainPath[p].node or
                            (n not in held.node and some m: domainPath[p].node | m.name = n.name.up)
retires_unknown_item      all r: Retire | r.item.holder in domainPath[r.holder] and r.item.holder.node = r.target
```

*In words:* one word names one entry in a document (`word-used-twice`), and one id names one item (`name-used-twice`). No document defines a word again that its path already defines, except by repeating the entry unchanged (`term-redefined`). A goal serves goals of its own document or of plan nodes above it (`realizes-not-a-goal`, `unknown-goal`), and never itself, directly or round a circle (`goal-cycle`). A plan never gives an inherited invariant's id to one of its own, and says nothing of a domain's item that a plan node above already adds, changes or retires (`inherited-item-redefined`). A guard names an invariant the document can see (`unknown-invariant`). A `for` block is for a node on the domain path, or for a child, not yet there, of one that is (`for-off-path`; a child written without a team is the blueprint's own, and is refused too where the parent's team has one of that name), and what it retires exists there (`retires-unknown-item`).

**Computed.** `traced[p]` means that `p` has a trace block, `below[p]` is `epic.p`, the documents that name `p` as their parent, and `use[p]` gives each term use the matcher found in `p`, with its word and whether it is qualified. A trace with an error is no trace of the model, and its steps are not known: while `p` has one, `invariant-unguarded` is not computed for `p`, and while `p` or a document below it has one, neither is `goal-unclaimed` for `p`.

```text
goal_unclaimed           { g: Goal | no (claims.g) and (traced[g.holder] or some below[g.holder]) }
                           where claims = Goal<:realizes + live<:reachesGoal
invariant_unguarded      { i: Invariant | traced[i.holder] and i not in (i.holder.steps & live).guards }
unknown_term             { t: Term | t.see not in visibleTerms[t.holder].words }
alias_used               { u: use[p] | u.word in u.term.aliases }
term_repeated            { t: Term | no t.for and some s: visibleTerms[t.holder] - t | s.holder != t.holder
                             and repeats[t, s] }                             -- then term_redefined is not reported
term_shared_by_siblings  { t: Term | some s: Term | some t.holder.pin and s.holder.pin.node = t.holder.pin.node
                             and s.holder.node != t.holder.node and some s.words & t.words and s.def = t.def }
word_ambiguous           { u: use[p] | not qualified[u] and some disj s, t: visibleTerms[p] |
                             u.word in s.words & t.words and s.def != t.def }
ref_in_domain            { s: Step | s.block.holder in DomainVersion and some s.ref }
for_item_effect          { x: items with a for + Retire }  labelled
                             retires  if x in Retire
                             changes  if the node, at the version on the path, has an item of x's name
                             new      otherwise
```

*In words:* a goal nothing serves, where the document has a trace or documents below it that could (`goal-unclaimed`). An own invariant that no live step guards, by its id or, for one that changes a node's, by the node's name for it (`invariant-unguarded`). A `see` that names no visible term (`unknown-term`). Text that uses an alias (`alias-used`). A document that repeats a term exactly as its path has it (`term-repeated`). Two subdomains of one parent with the same term (`term-shared-by-siblings`). A word with two meanings on the paths, used without saying which (`word-ambiguous`). A domain document that points at code (`ref-in-domain`). What each item of a `for` block does to its node (`for-item-effect`).

## 5. Layer 3: traces

```text
sig Lane  {}
sig Block { holder: one Holder, lanes: seq Lane }
sig Step  {
  block: one Block, lane: one Lane, id: one Id,
  next, back, realizes: set Step,
  reachesGoal: set Goal,
  guards: set Invariant,
  change: lone (new + modified + removed),
  ref: lone Text, why: lone Text,
  labelled: set Step                        -- the next and back edges that carry a label
}
fun live   = { s: Step | s.change != removed }
fun prec   = ^next                          -- a.prec: what a comes before
fun first, last                             -- the first and the last lane of the block
```

*In words:* a step is live unless the plan removes it. `prec` is the order of the flow: `b in a.prec` when a path of `next` edges leads from `a` to `b`. Order passes through removed steps too.

"Above" and "below" compare lanes by their place in the block, the first being the most abstract. Everything in this section is within one block.

**Facts.**

```text
too_many_lanes        1 <= #lanes <= 5
lane_name_invalid     no lane twice
step_before_lane      every step has a lane
no_steps              some Step
too_many_steps        #Step <= 40
name_used_twice_step  no two steps with one id
unknown_step          every written next, back and realizes finds its target
edge_across_lanes     all s: Step | (s.next + s.back).lane in s.lane
next_to_itself        no s: Step | s in s.next
next_cycle            no s: Step | s in s.^next
back_goes_forward     all s: Step | s.back in s + { b: Step | s in b.prec }
realizes_not_above    all s: Step, m: s.realizes | m.lane above s.lane
                      and some s.reachesGoal implies s.lane = first
```

*In words:* a block has one to five lanes, one to forty steps, and no two steps of one id. `next` and `back` stay in their lane. A step never follows itself, directly or round a circle. `back` goes to the step itself or to one before it. A step realizes steps in lanes above, and only a step of the first lane reaches a goal.

**Warnings and notes.**

```text
lane_empty          { l: Lane | no lane.l }
lane_disconnected   { l: Lane | some a, b: live & lane.l | b not in a.*(next + ~next + back + ~back) }
many_steps          #Step > 20
step_without_why    { s: live | s.lane != first and no s.realizes & live and no s.why }
reference_repeated  a target written twice under one keyword
next_unlabelled     { s: Step | #s.next > 1 and some s.next & s.labelled and s.next not in s.labelled }
realizes_redundant  { s: live, m: s.realizes & live | some k: (s.realizes & live) - m |
                      m in k.^(realizes :> live) }
back_unlabelled     { s: Step, b: s.back | b not in s.labelled }
```

*In words:* a lane with no steps (`lane-empty`), or whose live steps no edges join into one piece, through removed steps too (`lane-disconnected`). More than twenty steps (`many-steps`). A live step below the first lane that realizes nothing and does not say why (`step-without-why`). A target named twice (`reference-repeated`). A branch where only some arms say when they are taken (`next-unlabelled`). A live step that realizes another both directly and through a third, all of them live (`realizes-redundant`). A return with no condition (`back-unlabelled`).

**Divergences of [trace.md](trace.md), 5.2.**

```text
fun up[n: Step, u: Lane]   = { m: n.realizes & live | m.lane = u }
fun real[m: Step, l: Lane] = { n: live | n.lane = l and m in n.realizes }
fun R                      = live <: realizes :> live       -- links between live steps
```

*In words:* `up[n, u]` is what `n` realizes in lane `u`; `real[m, l]` is what realizes `m` in lane `l`; only live steps count.

```text
implementation-only = { n: live | n.lane != first and no n.R }

unrealized          = { m: live | m.lane != last and no R.m }

merged              = { n: live, u above n.lane | #up[n, u] >= 2 }

expanded            = { m: live, l below m.lane | #real[m, l] >= 2 }

scattered           = { m: live, l below m.lane | let r = real[m, l] | #r >= 2 and
                        some x: live - r | x.lane = l and some x.R and
                          some r1, r2: r | x in r1.prec and r2 in x.prec }

inverted[l]         = { a, b: live | a.lane = b.lane and a.lane above l and b in a.prec and
                        some rb: real[b, l], ra: real[a, l] - rb | ra in rb.prec and
                        no   ra: real[a, l], rb: real[b, l] - ra | rb in ra.prec }

reordered           = { a, b: live, l: Lane | a->b in inverted[l] and
                        no c: live & a.lane.~lane | c in a.prec and b in c.prec and
                          (a->c in inverted[l] or c->b in inverted[l]) }

skipped             = { m: live, k: Lane | k strictly between m.lane and last and
                        some n: live | n.lane below k and m in n.realizes and
                          no s: live | s.lane = k and s in n.^R and m in s.^R }
```

*In words, in the same order:*

- **implementation-only:** a live step below the first lane that realizes no live step.
- **unrealized:** a live step above the last lane that no live step realizes.
- **merged:** one step realizes two or more steps of one lane.
- **expanded:** two or more steps of one lane realize one step.
- **scattered:** between two steps that realize `m` comes another step of their lane that realizes something else.
- **inverted:** `a` comes before `b`, but in lane `l` some step for `b` comes before a step for `a`, and never the other way round.
- **reordered:** the inverted pairs with no step between them that already explains the inversion.
- **skipped:** a step below lane `k` realizes `m` directly, and lane `k` has no step that stands between the two.

The model gives the *sets*. The witnesses a record carries (`nodes`, `route`) and the order of the list are a function of the block's order of steps, given in trace.md; they add nothing to when a record exists. Read against the definitions (5.2), the reference algorithm (5.4) and the program, these seven sets show no difference.

*Unresolved* and *stale* (5.3) depend on the reader's plugins and are outside the model.

## 6. Layer 3b: contracts

```text
sig Cond { block: one Block, id: one Id, text: lone Text }
sig Step { …, requires, ensures, ends: set Cond, changes: set Term }
```

*In words:* a condition belongs to one block, and has a text or not.

```text
fun provides[c: Cond] = { s: live | c in s.ensures }
fun start             = { s: Step | no next.s }
fun end               = { s: Step | no s.next }
assumed[l: Lane]      = (live & lane.l).requires - (live & lane.l).ensures
fun without[c: Cond]  = { s: start | c not in assumed[s.lane] }
fun ended[c: Cond]    = { s: live | c in s.ends - s.ensures }
fun open[c: Cond]     = (Step - provides[c]) <: (next + back)

established           = { s: Step, c: Cond | no without[c] & s.*~(open[c]) and no ended[c] & s.^~(open[c]) }
```

*In words:* a lane assumes what it requires and never ensures; that holds where the lane starts. `c` is established at `s` when on every route to `s` it is true at the start or made true on the way, and not ended after that. The formula says it by its opposite: going back from `s` along `next` and `back` edges that leave steps not providing `c`, one reaches no start that is without `c`, and no step before `s` that ends it. A step that both ends and ensures `c` leaves it true. `s` itself is before `s` where a loop leads from it back to it. This is the definition by routes; a route may go round a loop. trace.md, section 3, computes the same as the greatest solution of its equations for `IN` and `OUT`; that the two agree is property K11.

```text
unestablished     = { s: live, c: s.requires - s.established }

dropped           = { m: live, l below m.lane | some real[m, l] and
                      some m.ensures - real[m, l].ensures }

unguarded-change  = { s: live, i: effective[s.block.holder] - s.guards |
                      some i.mentions & s.changes }

partly-reached    = let p = { s: live | s.lane = first and some s.reachesGoal } |
                    { e: end - p | some p and some s: start - p | s.lane = first and
                        e in s.*((Step - p) <: (next + back) :> (Step - p)) }
```

*In words, in the same order:*

- **unestablished:** a step requires a condition that is not true on every route to it: nothing on the route makes it true, or a step on it ends it.
- **dropped:** a step has realizers in a lane, and none of them ensures something the step ensures.
- **unguarded-change:** a step changes a term that an invariant it can name mentions, and does not guard it.
- **partly-reached:** an end of the first lane that some route from a start comes to, round loops too, without passing a live step that reaches any goal. A block whose first lane reaches no goal has none.

The first three are empty for a block where no step uses `requires`, `ensures`, `ends` or `changes`. The last one reads the flow and the goals only, so any block can have it.

```text
condition_text_repeated         a condition written with a text twice
condition_without_text          { c: Cond | no c.text }
changes_unknown_term            a changes that finds no term
condition_required_and_ensured  { s: Step | some s.requires & s.ensures }
condition_ended_and_ensured     { s: Step | some s.ends & s.ensures }
```

*In words:* a condition defined twice (`condition-text-repeated`) or never (`condition-without-text`); a changed word that is no term (`changes-unknown-term`); a step that both needs and makes true one condition (`condition-required-and-ensured`), or ends and makes true one (`condition-ended-and-ensured`).

### What differs from a plain reading of the documents

The model names a few things the documents leave implicit:

- `Node` is separate from `DomainName`, because trees span teams; without it `domain-needs-team` cannot be said.
- `TopPlan.pins` may be empty: a sketch with no domain yet is a valid blueprint.
- A story may have `for` blocks too. They are read against its epic's domain path.
- `subdomain-name-mismatch` uses `^up`, not `up`: `library.a.b` may pin `library` directly. `for-off-path` does use one `up`: a new child is exactly one segment below a node on the path.
- `name-used-twice` is a condition over items rather than lexical, since renaming (K9) relies on it.

## 7. Every rule and its place

**model** rules are defined above, in the section named. **lexical** rules are decided while reading lines, before there is a structure, or are limits on the length of a text or a list. **administrative** rules are about frontmatter, the body, the review log and adoption. **reader-dependent** rules depend on what this reader holds or has installed.

| Rule | Id | Severity | Place | Definition, or why it is outside |
|---|---|---|---|---|
| `foreign-format` | `SYNTAX01` | error | lexical | Reading lines. |
| `tab-in-block` | `SYNTAX02` | error | lexical | Reading lines. |
| `wrong-indentation` | `SYNTAX03` | error | lexical | Reading lines. |
| `comment-in-block` | `SYNTAX04` | error | lexical | Reading lines. |
| `word-after-kind` | `SYNTAX05` | warning | lexical | Reading lines. |
| `block-empty` | `SYNTAX06` | error | lexical | Reading lines. |
| `unknown-keyword` | `SYNTAX07` | warning | lexical | Reading lines. |
| `keyword-not-lowercase` | `SYNTAX08` | error | lexical | Reading lines. |
| `colon-after-keyword` | `SYNTAX09` | error | lexical | Reading lines. |
| `keyword-misplaced` | `SYNTAX10` | error | lexical | Reading lines. |
| `keyword-repeated` | `SYNTAX11` | error | lexical | Reading lines. |
| `header-incomplete` | `SYNTAX12` | error | lexical | Reading lines. |
| `attribute-without-item` | `SYNTAX13` | error | lexical | Reading lines. |
| `value-missing` | `SYNTAX14` | error | lexical | Reading lines. |
| `value-not-allowed` | `SYNTAX15` | error | lexical | Reading lines. |
| `name-invalid` | `SYNTAX16` | error | lexical | Reading lines. |
| `reference-with-spaces` | `SYNTAX17` | error | lexical | Reading lines. |
| `ref-invalid` | `SYNTAX18` | warning | lexical | The form of a text. |
| `ref-in-domain` | `SYNTAX19` | warning | model | Section 4, computed. |
| `trace-without-heading` | `SYNTAX20` | warning | administrative | Where the block stands under headings, for comment anchors. |
| `step-before-lane` | `SYNTAX21` | error | model | Section 5, facts: every step has a lane. |
| `no-steps` | `SYNTAX22` | error | model | Section 5, facts. |
| `lane-empty` | `SYNTAX23` | warning | model | Section 5, warnings. |
| `lane-name-invalid` | `SYNTAX24` | error | model | Section 5, facts; the length of a name is lexical. |
| `for-misplaced` | `SYNTAX25` | error | lexical | Where a declaration stands in its block. |
| `retires-without-for` | `SYNTAX26` | error | lexical | Where a declaration stands in its block. |
| `for-in-domain` | `SYNTAX27` | warning | lexical | Which keywords a kind of document has. |
| `too-many-lanes` | `SYNTAX28` | error | model | Section 5, facts. |
| `many-steps` | `SYNTAX29` | warning | model | Section 5, warnings. |
| `too-many-steps` | `SYNTAX30` | error | model | Section 5, facts. |
| `too-many-items` | `SYNTAX31` | warning | lexical | Length of a list. |
| `text-too-long` | `SYNTAX32` | warning | lexical | Length of a text. |
| `term-too-long` | `SYNTAX33` | error | lexical | Length of a text. |
| `name-used-twice` | `MODEL01` | error | model | Sections 4 and 5, facts: one id, one item, and no two steps of one id. |
| `names-differ-in-case` | `MODEL02` | warning | lexical | Compares the letters of ids. |
| `word-used-twice` | `MODEL03` | error | model | Section 4, facts. |
| `unknown-step` | `MODEL04` | error | model | Section 5, facts. |
| `unknown-goal` | `MODEL05` | error | model | Section 4, facts. |
| `unknown-invariant` | `MODEL06` | error | model | Section 4, facts. |
| `unknown-term` | `MODEL07` | warning | model | Section 4, computed. |
| `changes-unknown-term` | `MODEL08` | warning | model | Section 6. |
| `retires-unknown-item` | `MODEL09` | error | model | Section 4, facts. |
| `parent-reference-without-parent` | `MODEL10` | error | model | Section 1: a written `parent#` finds its target. |
| `domain-needs-team` | `MODEL11` | error | model | Section 3, computed. |
| `reference-repeated` | `MODEL12` | warning | model | Section 5, warnings. |
| `ref-unresolved` | `MODEL13` | warning | reader-dependent | What a plugin says. |
| `ref-stale` | `MODEL14` | warning | reader-dependent | What a plugin says. |
| `word-ambiguous` | `MODEL15` | error | model | Section 4, computed. |
| `alias-used` | `MODEL16` | warning | model | Section 4, computed. |
| `term-redefined` | `MODEL17` | error | model | Section 4, facts. |
| `inherited-item-redefined` | `MODEL18` | error | model | Section 4, facts. |
| `term-repeated` | `MODEL19` | note | model | Section 4, computed. |
| `term-shared-by-siblings` | `MODEL20` | note | model | Section 4, computed. |
| `edge-across-lanes` | `MODEL21` | error | model | Section 5, facts. |
| `next-to-itself` | `MODEL22` | error | model | Section 5, facts. |
| `next-cycle` | `MODEL23` | error | model | Section 5, facts. |
| `back-goes-forward` | `MODEL24` | error | model | Section 5, facts. |
| `lane-disconnected` | `MODEL25` | warning | model | Section 5, warnings. |
| `next-unlabelled` | `MODEL26` | warning | model | Section 5, warnings. |
| `back-unlabelled` | `MODEL27` | warning | model | Section 5, warnings. |
| `condition-text-repeated` | `MODEL28` | warning | model | Section 6. |
| `condition-without-text` | `MODEL29` | note | model | Section 6. |
| `condition-required-and-ensured` | `MODEL30` | warning | model | Section 6. |
| `condition-ended-and-ensured` | `MODEL31` | warning | model | Section 6. |
| `realizes-not-above` | `MODEL32` | error | model | Section 5, facts. |
| `realizes-not-a-goal` | `MODEL33` | error | model | Section 4, facts. |
| `realizes-redundant` | `MODEL34` | warning | model | Section 5, warnings. |
| `goal-cycle` | `MODEL35` | error | model | Section 4, facts. |
| `goal-unclaimed` | `MODEL36` | warning | model | Section 4, computed. |
| `invariant-unguarded` | `MODEL37` | warning | model | Section 4, computed. |
| `step-without-why` | `MODEL38` | warning | model | Section 5, warnings. |
| `for-off-path` | `MODEL39` | error | model | Section 4, facts. |
| `for-item-effect` | `MODEL40` | note | model | Section 4, computed. |
| `stop-incomplete` | `MODEL41` | warning | model | A stop with no `says` or no `shows`. No other definition reads a stop (K18). |
| `without-finds-nothing` | `MODEL42` | warning | model | K18: the records of the trace with the steps removed, less those of the trace, are none. |
| `steps-not-told` | `MODEL43` | note | model | K18: the live steps of the lane told that are shown by no stop and realize no shown step (in R⁺). |
| `stop-older-than-step` | `MODEL44` | note | administrative | Compares two versions of the document (`kalka check --base`). |
| `file-unreadable` | `DOC01` | blocking | administrative | The body or its review log. |
| `frontmatter-not-closed` | `DOC02` | blocking | administrative | Frontmatter. |
| `body-not-closed` | `DOC03` | blocking | administrative | The body or its review log. |
| `format-unknown` | `DOC04` | error | administrative | Frontmatter. |
| `kalka-id-invalid` | `DOC05` | blocking | administrative | Frontmatter. |
| `owner-missing` | `DOC06` | blocking | administrative | Frontmatter. |
| `owner-invalid` | `DOC07` | blocking | administrative | Frontmatter. |
| `parent-invalid` | `DOC08` | warning | administrative | Frontmatter. |
| `domain-name-invalid` | `DOC09` | warning | administrative | Frontmatter. |
| `domain-name-reserved` | `DOC10` | error | administrative | Frontmatter. |
| `domain-version-invalid` | `DOC11` | warning | administrative | Frontmatter. |
| `domain-key-on-blueprint` | `DOC12` | warning | administrative | Frontmatter. |
| `issue-invalid` | `DOC13` | warning | administrative | Frontmatter. |
| `issue-plugin-unknown` | `DOC14` | note | administrative | Frontmatter. |
| `archive-time-invalid` | `DOC15` | warning | administrative | Frontmatter. |
| `not-published` | `DOC16` | note | administrative | Frontmatter. |
| `parent-not-found` | `DOC17` | error | reader-dependent | A document is not here. |
| `parent-cycle` | `DOC18` | error | model | Section 3, facts: of plans, and of domains. |
| `two-parents` | `DOC19` | error | model | Section 3, facts. |
| `story-names-domains` | `DOC20` | error | model | Section 3, facts. |
| `subdomain-name-mismatch` | `DOC21` | error | model | Section 3, facts. |
| `ancestor-versions-differ` | `DOC22` | warning | model | Section 3, computed. |
| `plans-not-here` | `DOC23` | unchecked | reader-dependent | A document is not here. |
| `domain-not-here` | `DOC24` | unchecked | reader-dependent | A document is not here. |
| `parent-domain-newer` | `DOC25` | note | model | Section 3, computed over what is held. |
| `domain-newer` | `DOC26` | note | reader-dependent | Compares with a newer version, if one is held. |
| `domain-moved` | `DOC27` | note | reader-dependent | A tombstone of the moved domain is held. |
| `invariant-gone-in-newer` | `DOC28` | note | reader-dependent | Compares with a newer version, if one is held. |
| `alias-in-new-version` | `DOC29` | note | administrative | About a release and the documents it reaches. |
| `proposal-open` | `DOC30` | note | administrative | What the domain owner decided, from the review log. |
| `proposal-declined` | `DOC31` | note | administrative | What the domain owner decided, from the review log. |
| `adopted-unreleased` | `DOC32` | note | administrative | What the domain owner decided, from the review log. |
| `adopted-released` | `DOC33` | note | administrative | What the domain owner decided, from the review log. |
| `second-review-log` | `DOC34` | warning | administrative | The body or its review log. |
| `log-text-unparsed` | `DOC35` | warning | administrative | The body or its review log. |
| `entry-edited` | `DOC36` | warning | administrative | The body or its review log. |
| `entry-repeated` | `DOC37` | warning | administrative | The body or its review log. |
| `entry-too-large` | `DOC38` | blocking | administrative | The body or its review log. |
| `entry-not-closed` | `DOC39` | blocking | administrative | The body or its review log. |
| `entry-heading-level` | `DOC40` | warning | administrative | The body or its review log. |
| `comment-on-removed` | `DOC41` | warning | administrative | The body or its review log. |
| `comment-on-earlier-version` | `DOC42` | note | administrative | The body or its review log. |

## 8. Properties

What kalka claims about itself, over the model. **Checked by** says how each is verified. *Argued* means the reason is given here and nothing more.

### Decidability and cost

**K1. Every check ends.** A document denotes a finite structure, and each rule and divergence is a formula of first-order logic with transitive closure over it. Such formulas are decided in polynomial time, so the language is not Turing complete.
*In words:* no document can make a check run forever.
Checked by: argued. The costliest class is *reordered*. It compares pairs of steps in a lane, and for each lane below looks at pairs of their realizers: with `n` steps and `l` lanes at most `l · n⁴`, about 10 million comparisons at the limits of 40 steps and 5 lanes, and far fewer in practice, since one step's realizers are few. This is a statement about the formulas, not about the program; that is K2.

**K2. Every check's cost is bounded by the documented limits.**
*In words:* a document within the limits is checked quickly.
Checked by: Go, for goals that share goals (`TestSharedGoals`), and for a trace at the limits, 40 steps in 5 lanes with every link that may be there (`BenchmarkAtLimits`, about 0.1 seconds).

### Determinism

**K3. The result depends on the content alone.** Validation and graph divergences, with their order, are a function of the block; for *unguarded-change* and `changes-unknown-term`, of the block and the documents of its knowledge path.
*In words:* two people with the same files see the same list, in the same order.
Checked by: Go, for the divergences and warnings of a trace (`TestContentAlone`).

### Faithfulness

**K4. The program reports exactly the model's sets.**
*In words:* nothing extra, nothing missing.
Checked by: Go, for sections 5 and 6 (`TestProgramIsModel`). `internal/blueprint/modelref` is a second implementation, written from this document as plain sets and relations. Its test compares every error, warning, note and divergence of 3000 random traces, and of as many with a change that may break a rule, with the program's, with the nodes and the order of the list. A trace with several errors may show only some, those that may follow from another being held back; the test asks that one is shown and none is made up. `go test -fuzz FuzzProgramIsModel ./internal/blueprint/modelref` looks further. `reference-repeated` and `condition-text-repeated` are outside, being about a line written twice. The rules of sections 3 and 4 are not compared.

### Consistency of the rules

**K5. Every rule can fire, and can stay silent.** For each rule there is a structure that triggers it and one that does not.
*In words:* no rule is dead, and none is always on.
Checked by: Alloy, which also asks more of an error: that it can be the only one. Two never are. `next-to-itself` is a case of `next-cycle`, kept for its plainer message. `parent-cycle` among domains needs a link that `subdomain-name-mismatch` refuses, since names that only get longer never come back; its message shows the whole circle. Outside the check are what the relations cannot hold (`two-parents`, `story-names-domains`, `parent-reference-without-parent`, `realizes-not-a-goal` and `unknown-step` by their form, `reference-repeated` and `condition-text-repeated` because a set holds a thing once, `changes-unknown-term` because the word finds nothing) and the count of `too-many-steps`.

**K6. A trace with no warnings exists for each number of lanes from 1 to 5.**
*In words:* the rules never force a warning on an author.
Checked by: Alloy, with two steps in every lane, and without a divergence either.

**K7. Doing what a warning says creates no finding of the kinds named here.**

- (a) Dropping the direct link that `realizes-redundant` calls redundant adds no *skipped*, *unrealized* or *implementation-only* record.
- (b) Adding the `why` that `step-without-why` asks for changes no divergence.
- (c) Labelling the `next` edges for `next-unlabelled`, or the `back` edges for `back-unlabelled`, changes no divergence.

*In words:* following advice never makes things worse.
Checked by: (b) and (c) argued, since no divergence reads `why` or a label; (a) argued, since `realizes-redundant` counts live steps only, so the way through the other step is one the divergences follow too; a Go test (`TestRedundantLinkBesideARemovedStep`) has the case of a removed step. Alloy, for all three; Go, on the program (`TestFollowingAWarning`). The property names three classes on purpose: dropping a redundant link can turn a *scattered* record into a *reordered* one, because the direct link was also evidence of order.

### Monotonicity

**K8. What adding one `realizes` link does to each class.**

| Class | Records can be | Why |
|---|---|---|
| implementation-only, unrealized | only removed | Both say "no link", and a link was added. |
| merged, expanded | only added | Both count links; a count only grows. A record may list more steps. |
| scattered | both | The new realizer may be the step in between, which then stops scattering; or it may put a step in between. |
| reordered | both | It may add the first inversion, or a pair in the right order, which ends one. |
| skipped | both | A direct link past a lane adds one; a link to a step of that lane may close one. |
| dropped | both | The first realizer in a lane makes the question arise; one that ensures the condition answers it. |
| unestablished, unguarded-change, partly-reached | unchanged | They do not read links between steps. |

*In words:* it is safe to tell a reviewer that adding a missing link removes *unrealized*; it is not safe to say it can add nothing else.
Checked by: argued; Alloy, each "only" as a check and each "both" by an example of either.

### Invariance

**K9. Names carry no meaning.** Renaming ids one to one, so that no two become equal regardless of case, renames the output and changes nothing else. The order of `next`, `back` and `guards` lines under a step does not change which records exist.
*In words:* call a step what you like.
Checked by: Go (`TestNamesCarryNoMeaning`). The condition on case is needed for `names-differ-in-case` and `name-used-twice`. The order of `realizes`, `requires` and `ensures` does show: a record lists those in the order written.

**K10. Conservative extension.** Removing every `x-` line, every unknown keyword and every `requires`, `ensures`, `ends` and `changes` leaves the divergences of 5.2, and partly-reached, unchanged.
*In words:* optional keywords never change what was reported before them.
Checked by: argued, since neither the formulas of 5.2 nor partly-reached read them. A golden file holds the results of the traces that existed before the contract keywords (`testdata/trace`). In the Alloy files the divergences are in `trace.als`, which cannot name the contract relations. Go, on random traces (`TestConservativeExtension`).

**K18. A story claims nothing.** Removing every walkthrough changes no divergence and no diagnostic but those about the walkthroughs. What a stop finds with `without` S is records(trace with S removed) − records(trace), over class, step and names; it is not among the records of the trace.
*In words:* explaining a plan never makes it look better or worse.
Checked by: argued, since no formula of sections 3 to 6 but the one set of names reads a stop. Go, on every sample and on kalka's own design (`TestStoryClaimsNothing`, and `TestWithout` for the difference).

### Correctness of the contracts analysis

**K11. The greatest solution equals all routes.** On every valid lane, the greatest solution of the `IN` and `OUT` equations of trace.md, section 3, is `established` as section 6 defines it, with `back` edges.
*In words:* the quick calculation gives the right answer.
Checked by: Go, on 1000 random lanes of up to 8 steps, with loops and steps that end conditions, against a definition by routes (`TestEstablishedIsAllRoutes`); Alloy, which cannot compute a greatest solution, in two parts: `established` is a solution, and every solution is contained in it. It is the classic result that the greatest solution of a distributive analysis is the meet over all paths.
A check of this kind shows that two descriptions agree, not that they describe the right thing: while both said that `back` edges take no part, K11 held, and a plan whose loop used up a condition had no finding.

**K16. Loops only add findings.** Every *unestablished* and *partly-reached* record that the `next` edges alone give is there with the `back` edges too, with at least the same steps; a trace without `back` has the same records either way; and no other class reads `back`.
*In words:* a loop can break a promise, never mend one.
Checked by: argued: more edges make more routes, and both classes ask for one bad route. Go (`TestLoopsOnlyAdd`); Alloy, for the two classes.

**K17. A record's route shows its problem.** Each record of *unestablished* and *partly-reached* has a `route`, and no other record has one. The route begins at a start of the lane, and every step follows the one before it by the edge that is named. For *unestablished*, walking along it with what each step ensures and ends arrives at `s` without `c`; for *partly-reached*, it stops at `s`, an end, and passes no live step that reaches a goal.
*In words:* the example kalka gives is a real one.
Checked by: Go, by walking the route of every record of 3000 random traces (`TestRoutesShowTheProblem`). That it is the first of all such routes, by the order of trace.md, 5.5, is part of K4: `modelref` finds it in another way. Not in Alloy: that such a route exists is what the formulas of section 6 say.

### The hierarchy

**K12. Every knowledge path is finite and has no cycle,** given `parent-cycle` and `parent-cycle`, **and a story's domain path is its epic's.**
*In words:* looking upwards always ends, and a whole plan tree speaks one language.
Checked by: argued: `rootPlan` of a story and of its epic are the same plan. Alloy.

**K13. A subdomain only extends its parent.** Without `term-redefined`, `visibleTerms[d.pin] in visibleTerms[d]`, and no word of the parent has another definition in the child.
*In words:* a word learned above never means something else below.
Checked by: argued: `d.pin.*pin in d.*pin`, and `term-redefined` excludes a second definition: what it lets through repeats the entry. Alloy.

**K14. Adoption stays inside the plan's domains.** The node of a `for` block is on the domain path or one name segment below a node on it.
*In words:* a plan cannot propose changes to a domain it does not rest on.
Checked by: argued: this is `for-off-path`. Alloy.

### Expressiveness

**K15. What the language can say.** A trace is, per lane, a labelled graph without cycles plus edges that return; between lanes, a relation from lower to higher. Conditions are names that hold or do not. A glossary is a map from words to entries along a tree. Invariants and goals are names with a text.

What it cannot say, on purpose:

| Not expressible | The decision that keeps it out |
|---|---|
| Data: values, types, the state of a thing | The language says what happens, not how it is stored. A text says it to people. |
| Quantities and arithmetic | A limit such as "at most two renewals" is an invariant's text. kalka checks that it is guarded, not that it is true. |
| Time and duration | `next` is order, not time. |
| That a step needs a condition not to be true | `requires` names what is true; the opposite is a fact with a name of its own (trace.md, 6.4). |
| Links between trace blocks | A block is read on its own (trace.md, 7). |
| How two arms of a branch are chosen, or that both run | Labels are for people; a branch is any set of `next` edges. |
| That a goal is met or a test passes | kalka reports what is written; computed states never claim more. |

*In words:* kalka compares structure and names. Meaning stays with the people who write and review.

### Results of the Alloy checks

The files are in `formal/alloy/`, with the names of this document; `make formal` runs them ([formal/README.md](../formal/README.md)). A check says that no structure *up to the scope* breaks the property. It is evidence, not a proof: most mistakes in rules like these show in small structures.

| Property | Command | Scope | Result |
|---|---|---|---|
| K5 | `K5_*_alone` (22), `K5_parent_cycle_domain`, `K5_next_to_itself` | 3 of each, 4 Step | each error rule fires with all others kept; not `parent-cycle` of domains and `next-to-itself`, as K5 says |
| K5 | the other `K5_*` (33) | 3 of each, 4 Step; 5 Step for *scattered*, 21 for `many-steps` | each warning, note and divergence fires in a valid structure |
| K5 | `K5_silent` | 4 of each, 6 Step | a structure with something of every kind and no finding exists |
| K6 | `K6_1` to `K6_5` | 1 Block, 1 to 5 Lane, 2 Step in each | found for each number |
| K7 (a) | `K7a`, `K7a_reordered` | 6 Step, 4 Lane; 7 Step | holds; the reordered record the text speaks of exists |
| K7 (b), (c) | `K7bc`, `K7bc_not_empty` | 2 Block, 8 Step, 3 Lane | holds |
| K8 | `K8_only` | 7 Step, 4 Lane | holds |
| K8 | `K8_*_added`, `K8_*_removed` | 7 Step, 4 Lane | an example of each direction exists for the four classes marked both |
| K11 | `K11_solution`, `K11_greatest`, `K11_not_empty`, `K11_smaller` | 6 Step, 1 Lane, 1 Cond | holds; each condition is computed on its own, so one is enough; a smaller solution exists, so which one is meant has to be said |
| K16 | `K16_unestablished`, `K16_partly_reached`, `K16_without_back`, `K16_*_added` | 6 Step, 1 Lane, 1 Cond, 1 Goal | holds; an example where a loop adds a record exists for each |
| K12 | `K12` | 5 of each of layers 0 and 1 | holds |
| K13 | `K13` | 5 of each of layers 0 and 1, and Term | holds |
| K14 | `K14` | 5 of each of layers 0 to 2 but Goal | holds |

Alloy 6.2.0, 2026-12-24, all 100 commands.

No check found a counterexample. As a control, the check of K7(a) finds one when `realizes-redundant` counts removed steps too.

## 9. Discrepancies

Places where the model, the documents and the program disagree are listed here, each with a small example, until the owner of the rules decides which side is right. None is open.
