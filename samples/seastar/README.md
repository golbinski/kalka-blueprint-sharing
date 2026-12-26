# Seastar

A sample about a complex real project, [Seastar](https://github.com/scylladb/seastar), a C++ framework for fast servers. ScyllaDB and Redpanda are built on it. The sample was written from the project's public code. The project's authors did not write or review it.

It covers one part of Seastar: how the threads work together without waiting for each other.

**Start with the story.** [How a shard falls asleep](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar#/walkthrough/sleep-when-idle.md/1) is a walkthrough in nine stops. You need to know nothing about Seastar, and the code is one click away at every stop. On your machine: `kalka view samples/seastar`, *Sleep when there is nothing to do*, *Walkthrough*.

Then read the plans in this order:

1. `shards-domain.md`: the words and the two rules everything else keeps
2. `run-on-another-shard.md`: one shard asks another to run a function
3. `sleep-when-idle.md`: the hard part, how a shard sleeps without missing a message
4. `disk-domain.md` and `read-from-disk.md`: how requests wait for their turn at the disk

Try this: the last stop of *What if a message comes just then?* takes step C6 away, and kalka finds what goes wrong. Write `without C7` there instead, and see what it finds then.
