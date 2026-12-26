# Learn from real projects

Four small sets of plans about code that people use. Each opens in your browser, with the lines of code beside its steps.

| Open | What it shows |
|---|---|
| [Healthchecks](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/healthchecks) | A change that was really made, and undone a year later. kalka finds in its plan what went wrong. Start here: it is small. |
| [CertMagic](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/certmagic) | A step that can stop halfway, and the question `kalka what-if` asks about it. |
| [Seastar](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar) | A complex system, where several plans keep one rule together. It has a walkthrough. |
| [AgNesse](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/agnesse) | Two gaps in code as it is today. |

They were written from the projects' public code. The projects' authors did not write or review them.

## Let one explain itself

In Seastar each thread, called a shard, sleeps when it has no work. Other shards send it messages. What if one comes just while it falls asleep?

[How a shard falls asleep](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar#/walkthrough/sleep-when-idle.md/1) tells it in nine stops. Read a stop, press *Next*, and choose *Show me how* where you want to see the code.

The second story is about the message that comes just then. Its last stop takes a step away: before a shard sleeps, it looks once more for messages. What if somebody removes that, because it looks like a repetition? kalka shows it at the stop: the shard sleeps, and on that route nobody made sure that no message is waiting.

A walkthrough is written into the plan. [Explain it step by step](walkthrough.md) says how to get one for your own.

## More to read

- [library](../../samples/library/README.md) and [lending](../../samples/lending/README.md) are invented. They show what a team does with its plans: approvals, versions and proposals.
- [kalka's own design](../../design/README.md) is written in kalka too, and changes with its code.
- `kalka samples` copies all samples into Personal, where you can change them.

Next: [show a plan to somebody](share.md).
