---
kalka_parent: kalka.language
repo: golbinski/kalka
base_sha: 07cea680744e2e8d401ab9b6000e7a915bd58c2b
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
  next B2
step B2: They learn which stops name nothing, and what each missing step breaks
  realizes G3
  realizes G4
  next B3
step B3: A reader goes through it stop by stop, and sees the code when they ask
  realizes G1
  realizes G2
  next B4: a step is changed later
step B4: Whoever changes the step is told which stops to read again
  realizes G3

lane code

step C1: Read the block, with the lexis every typed block has
  realizes B1
  ref gh:internal/blueprint/walkthrough.go#L117-L148
  guards kalka.language#one-name
  next C2
step C2: Find what shows and without name
  realizes B2
  ref gh:internal/blueprint/walkthrough.go#L151-L204
  guards kalka.language#fix-named
  guards broken-trace-is-silent
  next C3
step C3: Read the trace without the steps a stop takes away, and keep what is found only then
  realizes B2
  ref gh:internal/check/walkthrough.go#L317-L358
  guards findings-stay-in-stop
  guards kalka.language#story-claims-nothing
  next C4
step C4: Say which steps no walkthrough tells
  realizes B2
  ref gh:internal/check/walkthrough.go#L219-L229
  next C5: with a commit to compare with
  next C6: without one
step C5: Name the stops whose step changed since the commit and that did not change themselves
  realizes B4
  ref gh:internal/check/walkthrough.go#L362-L388
step C6: Resolve what the stops name, for the page to show
  realizes B3
  ref gh:internal/check/walkthrough.go#L114-L155
  guards findings-stay-in-stop
  next C7
step C7: List the stops in the document, and open one with those before it
  realizes B3
  ref gh:web/src/Walkthrough.tsx#L323-L455
  next C8
step C8: Show the code of the step when the reader asks
  realizes B3
  ref gh:web/src/Walkthrough.tsx#L118-L159
```

## Invariants

```invariants
invariant findings-stay-in-stop: What a stop finds without a step is shown at that stop, and is no finding about the plan
  why the plan has the step; only the story takes it away

invariant broken-trace-is-silent: While a trace has an error, no stop is said to name an unknown step
  why the step may stand in the trace that could not be read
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

## From the file to the screen

```walkthrough
stop W1: Someone writes the story below the trace
  says The story is a block in the plan it explains, so it goes wherever the
    plan goes. kalka reads it as it reads a trace: one line says one thing.
  shows C1
  how The heading above the block becomes its title.

stop W2: Does every step it names exist?
  says Plans change, and a step gets another name or goes away. Then the
    story would talk about something that is not there. So kalka looks up
    every name.
  shows C2
  shows broken-trace-is-silent
  how `d.shown` knows the names of the document. While a trace has an
    error, the check of the steps keeps quiet.

stop W3: What is this step for?
  says A stop can take a step away. kalka then reads the trace once more, as
    if the step did nothing, and keeps only what it did not find before. That
    is what the step is there to prevent.
  shows C3
  shows findings-stay-in-stop
  how `had` holds what is found with the step. Only what is not in it goes on.

stop W4: The page gets a finished story
  says kalka hands the page each stop with the text of its steps and with what
    is found. The page looks for no findings itself, so it and the command
    cannot disagree.
  shows C6

stop W5: One stop at a time
  says The reader sees one stop, and the two before it. The next ones are not
    listed, because they would give the story away.
  shows C7
  how `folded` counts the stops that are out of sight.

stop W6: The code is there for those who ask
  says Nobody has to look at code to follow the story. Whoever wants to see it
    gets the lines of the step, marked, with a few around them.
  shows C8
```
