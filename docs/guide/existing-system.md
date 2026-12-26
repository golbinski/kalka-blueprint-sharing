# Describe an existing system

At the end you have a document that says what a system does today, with every step linked to its code. Write one before you change something that nobody has written down.

The same blocks describe a system as it is. The goals say what it does for its users, the invariants what its code really keeps, and the trace has no `change` lines.

## 1. Start from the code

Read the code first, and write a step for each thing it does, in the order it happens. Include the steps nobody asked for: guards, retries, clean-up. Then add the lane above it, in the words of the people who use the system.

This is `docs/systems/reminders.md`:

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
````

`repo` and `base_sha` say which code the `ref` lines point to, so they stay right when the code moves on.

## 2. Read what kalka says

```console
$ kalka check docs/systems
docs/systems/reminders.md:29: divergence: step C2: implementation-only: realizes no step above
1 file checked: 1 divergence
```

That is right as it is: only the code needs C2, and its `why` says what for. In a document about today's system, such steps are often what a reader looks for.

## 3. Check what you wrote against the code

- Check every invariant against the code: one that holds only sometimes is not an invariant.
- Put weaknesses and surprises in the text, under a heading of their own.
- A trace shows order, not time. Say in the text when a step runs in the background.

An agent can write the first version, and [knows how](../agents.md). Read its invariants with care: they are claims about your code.

Plans of four real systems are in [Learn from real projects](samples.md). To send yours to somebody, see [Show a plan to somebody](share.md).

Next: [explain it step by step](walkthrough.md).
