---
kalka_parent: kalka.language
repo: golbinski/kalka
base_sha: 71d40ebfaea6131936e9196f55525c11386ed98e
---

# Explain a trace as a story

## Context

A trace shows everything at once. That is good for looking something up, and hard for somebody who sees the system for the first time. A walkthrough tells one way through a trace, stop by stop, in the words of the people who use the system. It is a typed block in the plan it explains, so it is reviewed, released and shared with it.

## Goals

```goals
goal G1: A person who sees the system for the first time follows one way through it, one stop at a time

goal G2: At every stop the code is one click away, and nobody has to look at it

goal G3: A story that names something the plan does not have, or that fell behind it, is found

goal G4: Whoever reads a stop sees what goes wrong without a step
```

## Trace

```trace
lane business

step B1: Someone tells the story in the plan, beside its trace
  realizes G1
  change new
  next B2
step B2: They learn which stops name nothing, and what each missing step breaks
  realizes G3
  realizes G4
  change new
  next B3
step B3: A reader goes through it stop by stop, and sees the code when they ask
  realizes G1
  realizes G2
  change new
  next B4: a step is changed later
step B4: Whoever changes the step is told which stops to read again
  realizes G3
  change new

lane code

step C1: Read the block, with the lexis every typed block has
  realizes B1
  guards kalka.language#one-name
  change new
  next C2
step C2: Find what shows and without name
  realizes B2
  guards kalka.language#fix-named
  guards broken-trace-is-silent
  change new
  next C3
step C3: Read the trace without the steps a stop takes away, and keep what is found only then
  realizes B2
  guards findings-stay-in-stop
  guards story-claims-nothing
  change new
  next C4
step C4: Say which steps no walkthrough tells
  realizes B2
  change new
  next C5: with a commit to compare with
  next C6: without one
step C5: Name the stops whose step changed since the commit and that did not change themselves
  realizes B4
  change new
step C6: Give the page the walkthroughs, with everything resolved
  realizes B3
  guards findings-stay-in-stop
  change new
  next C7
step C7: List the stops in the document, and open one with those before it
  realizes B3
  change new
  next C8
step C8: Show the code of the step when the reader asks
  realizes B3
  change new
```

## Invariants

```invariants
invariant findings-stay-in-stop: What a stop finds without a step is shown at that stop, and is no finding about the plan
  why the plan has the step; only the story takes it away

invariant broken-trace-is-silent: While a trace has an error, no stop is said to name an unknown step
  why the step may stand in the trace that could not be read
```

A rule for the language itself:

```invariants
for kalka.language
invariant story-claims-nothing: A walkthrough changes no other finding about its document
  why it explains the plan, and an explanation must not be able to make a plan look complete
```

## Cases

- An address with a stop that is no longer there opens the walkthrough at its first stop.
- A step whose code cannot be read says why, as the step's own panel does. The story goes on without it.
- The commit to compare with does not have the plan, the stop or the step: nothing is said, as there is nothing to compare.
- A step is changed and its stop is changed too: somebody has read the stop again, so nothing is said.

## Out of scope

- A walkthrough cannot show a step of another plan. The language has no reference to one, and a trace stands on its own. The story can name the other plan in words.
- kalka cannot tell whether a story is true. That stays with whoever reviews the plan.
- No walkthrough is made up for a plan that has none, no progress is remembered, and the app does not edit one.
