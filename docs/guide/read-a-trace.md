# Read a trace

At the end you can read a trace someone else wrote, and you know what kalka's most common findings ask of you.

Does the plan have a [walkthrough](walkthrough.md)? Start there: it tells the
trace stop by stop.

## Five things to start with

You need no training to start, and it gets easier as you go. A diagram helps
more once you know its notation: in an experiment with university students,
those who had learned one got more out of a process diagram than those who
had not
([Ottensooser et al., 2012](https://doi.org/10.1016/j.jss.2011.09.023)).
They used another notation than kalka's, but expect something similar here:
your first trace may be slower to read than prose, and the next ones less so.

It is worth it because the lanes and links show what prose hides: a promise
that no step keeps, or a step that no goal asked for. Five things are enough
to start:

1. **Read the first `lane` from top to bottom.** It is the whole process in
   the words of the business.
2. **Follow `realizes` across.** It shows which steps below put a step above
   into effect.
3. **`requires` and `ensures` are the promises between steps.** What one step
   requires, a step before it has to ensure.
4. **`back` is a loop.** Ask what is still true the second time round.
5. **Findings are questions for you.** kalka compares names. You judge
   whether the plan is right.

You can always read the plan as plain Markdown. The blocks are written to be
read that way too.

## A finding is a question

kalka lists where the parts of a trace do not match. That can be a gap in the plan, a gap in how it is written, or how it should be. Three kinds come up first. Each starts with its name, so you can search for it.

## `dropped`: who keeps this promise?

A step promises something with `ensures`, and none of the steps that carry it out says so. *Your first plan* is about [one of these](../start/first-plan.md#3-read-what-it-found).

## `unrealized`: who does this?

In `reminders.md`, the desk should see who was reminded:

````markdown
# Remind members before a loan ends

```trace
lane business

step B1: A loan is due tomorrow
  next B2
step B2: The member gets a reminder
  next B3
step B3: The desk sees who was reminded

lane code

step C1: Find the loans due tomorrow
  realizes B1
  ref gh:src/loans/due.py#L10-L31
  next C2
step C2: Send the emails
  realizes B2
  ref gh:src/loans/remind.py#L5-L22
```
````

```console
$ kalka check reminders.md
reminders.md:10: divergence: step B3: unrealized: no step below realizes it
1 file checked: 1 divergence
```

Nothing in the code does B3. Is a step missing, or does the desk look somewhere else today?

## `unestablished`: is this true on every way?

In `kept-copy.md`, a copy is kept for a week:

````markdown
# Pick up a copy that is kept

```trace
lane business

step H1: A copy is kept for a member
  ensures kept: the copy is on the shelf of kept copies
  next H2: the member comes in time
  next H3: a week passes
step H2: The member takes the copy
  requires kept
step H3: The copy goes back to the others
  ends kept
  next H2: the member comes after all
```
````

```console
$ kalka check kept-copy.md
kept-copy.md:10: divergence: step H2: unestablished kept: not true on H1 → H3 → H2
1 file checked: 1 divergence
```

Follow the way kalka names, H1, H3, H2: the member comes after a week, and the copy is no longer there. What happens then?

## When a finding is right as it is

Leave it, and write the reason beside the step with `why`. A finding never fails a check. To ask what any of them means, run `kalka check --explain unrealized`; all of them are defined in [Traces](../trace.md#5-divergences).

Next: [ask “what if”](../what-if.md).
