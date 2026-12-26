# Explain it step by step

At the end your document tells how the system works as a story, one stop at a time, and somebody who never saw the code can follow it.

This page goes on with `docs/systems/reminders.md` from [Describe an existing system](existing-system.md).

## 1. Ask for a walkthrough

Your agent [knows how](../agents.md). Ask it:

```text
Walk me through how members are reminded
```

It looks for the plan that describes this, or writes one first. Then it adds the story at the end of it. This is `docs/systems/reminders.md` with two walkthroughs:

````markdown
---
repo: example/library
base_sha: 3f9c2a1
---
# How members are reminded today

```goals
goal G1: A member knows a day before that a loan ends
```

```invariants
invariant N1: A member gets at most one email a day about the same loan
```

```trace
lane business

step B1: A loan ends tomorrow
  next B2
step B2: The member gets an email
  realizes G1

lane code

step C1: Find the loans that end tomorrow
  realizes B1
  ref gh:src/loans/due.py#L10-L31
  next C2
step C2: Leave out the loans reminded today
  guards N1
  ref gh:src/loans/remind.py#L5-L12
  why the job runs again after a crash
  next C3
step C3: Send the emails
  realizes B2
  ref gh:src/loans/remind.py#L14-L22
```

## Weaknesses

An address that no longer works is not noticed: the email service
accepts every email, and nobody reads the answers.

## How a member is reminded

```walkthrough
stop W1: A loan ends tomorrow
  says The job looks for all loans that end tomorrow.
  shows C1

stop W2: Some members already have their email
  says The job may have stopped halfway and started again. A second
    email about the same loan would only annoy the member. So the job
    leaves out everybody it has reminded today.
  shows C2
  how The filter runs before the first email goes out.

stop W3: The others get their email
  says Now each of them knows a day before that the loan ends.
  shows C3
```

## What if the job forgets whom it reminded?

```walkthrough
stop V1: After a crash, everybody gets the same email again
  says The job starts from the beginning and sends to all of them.
  shows N1
  without C2
```
````

A `stop` is one step of the story. `says` tells it, `shows` names what it is about, and `how` is a sentence to read beside the code. `without` takes a step away, to show what it is for.

## 2. Read it

```sh
kalka view docs/systems
```

Open the plan and choose *Walkthrough*. *Next* goes on, *Show me how* opens the code of the step, and *The picture so far* shows the steps you know already.

The last stop takes C2 away. Below it stands what kalka then finds: no step keeps the promise N1 any more, that a member gets at most one email a day.

## 3. Correct what it says

```console
$ kalka check docs/systems
docs/systems/reminders.md:29: divergence: step C2: implementation-only: realizes no step above
1 file checked: 1 divergence
```

The finding is the one from before: a walkthrough changes nothing about the plan, and makes no plan look complete. kalka checks that a stop names steps that exist, and that taking a step away makes a difference. With `--verbose` it names the steps that no stop tells. With `--base` it names the stops to read again, because their step has changed.

**kalka cannot tell whether the story is true.** Compare each `says` and `how` with the code, or ask somebody who knows it.

## 4. Show it to somebody

Send the link of a stop, as [Show a plan to somebody](share.md) says. The story is part of the plan: it is reviewed with it, and a comment can stand on a single stop.

To see a longer one about real code, open [How a shard falls asleep](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar#/walkthrough/sleep-when-idle.md/1).

[The language](../language.md) lists every line of a walkthrough.

Next: [learn from real projects](samples.md).
