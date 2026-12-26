# Samples

## Real projects

Four projects that people use, each written down for kalka: what plans look like for real code, and what kalka says about them.

| Sample | What it is about | Look at it for |
|---|---|---|
| [healthchecks](healthchecks/README.md) | Alerts that must not be sent twice | what `kalka check` finds in a change that was really made, and undone a year later |
| [certmagic](certmagic/README.md) | Saving a certificate and its key | the question `kalka what-if` asks about a step that can stop halfway |
| [seastar](seastar/README.md) | Threads that sleep without missing a message | a complex system: several plans that keep one rule together, and a walkthrough that explains the hard part stop by stop |
| [agnesse](agnesse/README.md) | Test runs that wait for something that never comes | two gaps found in current code, not in its history |

Start with healthchecks. It is small.

Open one in the browser, with nothing to install:
[healthchecks](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/healthchecks),
[certmagic](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/certmagic),
[seastar](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar),
[agnesse](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/agnesse).

Or start with a story: [how a shard falls asleep](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar#/walkthrough/sleep-when-idle.md/1), the walkthrough of seastar.

## A lending library

Two invented samples show what a team does with its plans.

| Sample | Look at it for |
|---|---|
| [library](library/README.md) | an epic with two stories, approvals, and a domain with a subdomain |
| [lending](lending/README.md) | versions of a domain, a proposal and its adoption, and what warnings look like |

## On your machine

Open one in the app, read only:

```sh
kalka view samples/seastar
```

Or check it:

```sh
kalka check samples/seastar
```

`kalka samples` copies them all into Personal, to change them and try things.

## Where the real ones come from

They were written from the projects' public code and commit messages. In healthchecks and certmagic the outcome was known. The gaps in agnesse were found while its plan was written. They contain no code of the projects. The projects' authors did not write or review them. Every `ref` line points to the code at the commit in `base_sha`, so it stays right when the project moves on.

kalka's own design is not here. It is in [design](../design/README.md), and grows with kalka.
