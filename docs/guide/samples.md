# Learn from real projects

Four small sets of plans about code that people use. Each opens in your browser, with the lines of code beside its steps.

| Open | What it shows |
|---|---|
| [Healthchecks](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/healthchecks) | A change that was really made, and undone a year later. kalka finds in its plan what went wrong. Start here: it is small. |
| [CertMagic](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/certmagic) | A step that can stop halfway, and the question `kalka what-if` asks about it. |
| [Seastar](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar) | A complex system, where several plans keep one rule together. |
| [AgNesse](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/agnesse) | Two gaps in code as it is today. |

They were written from the projects' public code. The projects' authors did not write or review them.

## Take a step away

In Seastar each thread sleeps when it has no work. Before it sleeps, it looks once more for messages, and that is step C6. What if somebody removes it, because it looks like a repetition?

In a clone of [kalka's repository](https://github.com/golbinski/kalka), delete C6 from `samples/seastar/sleep-when-idle.md`, and let C5 go to C7:

```diff
   ensures seen: whoever sends from now on sees the mark
-  next C6: done
+  next C7: done
   next C9: another shard is doing this now
-step C6: Look for messages once more
-  realizes B3
-  ref gh:src/core/reactor.cc#L3082-L3087
-  requires seen
-  ensures empty: no message came before the mark was seen
-  guards shards#S1
-  next C7: there is none
-  next C9: there is one
 step C7: Ask the other sources of work if the shard may sleep
```

```console
$ kalka check samples/seastar
samples/seastar/run-on-another-shard.md:33: divergence: step C2: implementation-only: realizes no step above
samples/seastar/run-on-another-shard.md:43: divergence: step C4: implementation-only: realizes no step above
samples/seastar/sleep-when-idle.md:69: divergence: step C8: unestablished empty: not true on C1 → C3 → C4 → C5 → C9 → back C1 → C3 → C4 → C5 → C7 → C8
6 files checked: 3 divergences
```

The first two were there before. The third is new: C8 sleeps, and on that route nobody made sure that no message is waiting.

## More to read

- [library](../../samples/library/README.md) and [lending](../../samples/lending/README.md) are invented. They show what a team does with its plans: approvals, versions and proposals.
- [kalka's own design](../../design/README.md) is written in kalka too, and changes with its code.
- `kalka samples` copies all samples into Personal, where you can change them.

Next: [show a plan to somebody](share.md).
