---
kalka_kind: blueprint
kalka_parent: shards.disk
repo: scylladb/seastar
base_sha: 7cbf032d587ea37b9f4abb23e7635d6af2de88ec
---

# Sleep when there is nothing to do

The hard part of Seastar's main loop. A shard that decides to sleep and a shard that sends it a message can act at the same moment. Each must see what the other did, or the message waits while its receiver sleeps. The sender's side is in "Run a function on another shard", at the step that wakes the receiver.

A normal solution costs time on every message. Seastar puts the whole cost on the shard that goes to sleep, because it has nothing to do anyway.

```goals
goal G1: Work is done as soon as it is there
goal G2: An idle shard uses no processor time
```

```trace
lane idea

step B1: Look for work
  next B2: there is some
  next B3: there is none for a while
step B2: Do it
  realizes G1
  back B1: always
step B3: Make sure that others will wake this shard
  next B4
step B4: Sleep until something happens
  realizes G2
  back B1: woken

lane code

step C1: Look at every source of work: messages, disk, network, timers
  realizes B1
  ref gh:src/core/reactor.cc#L3479-L3490
  next C2: there is some
  next C3: there is none
step C2: Run the tasks that are ready
  realizes B2
  ref gh:src/core/reactor.cc#L3480
  back C1: always
step C3: Keep looking for a short time
  realizes B1
  ref gh:src/core/reactor.cc#L3507-L3510
  back C1: the time is not over
  next C4: the time is over
step C4: Mark this shard as sleeping
  realizes B3
  ref gh:src/core/reactor.cc#L3076
  ensures marked: senders can read that this shard sleeps
  next C5
step C5: Make every thread of the process see the mark
  realizes B3
  ref gh:src/core/reactor.cc#L3077-L3081
  requires marked
  ensures seen: whoever sends from now on sees the mark
  next C6: done
  next C9: another shard is doing this now
step C6: Look for messages once more
  realizes B3
  ref gh:src/core/reactor.cc#L3082-L3087
  requires seen
  ensures empty: no message came before the mark was seen
  guards shards#S1
  next C7: there is none
  next C9: there is one
step C7: Ask the other sources of work if the shard may sleep
  realizes B3
  ref gh:src/core/reactor.cc#L3559-L3572
  ensures agreed: every source will wake the shard
  guards shards.disk#D1
  next C8: all agree
  next C9: one has work
step C8: Sleep until something happens
  realizes B4
  ref gh:src/core/reactor.cc#L3511-L3516
  requires seen
  requires empty
  requires agreed
  next C9
step C9: Take the mark away
  realizes B4
  ref gh:src/core/reactor.cc#L3574-L3579
  ends marked
  ends seen
  ends empty
  ends agreed
  back C1: always
```

## How a shard falls asleep

```walkthrough
stop W1: A shard runs out of work
  says Seastar runs one thread on each processor core and calls it a shard.
    Ours has just looked everywhere: messages, disk, network, timers.
    There is nothing to do.
  shows C1
  how `check_for_work` looks at all sources, in every round of this loop.

stop W2: It does not give up at once
  says Falling asleep and waking up take time too. So the shard keeps
    looking for a short moment. New work may arrive right then.
  shows C3
  how Only after `max_poll_time` without any work does it try to sleep.

stop W3: Now it wants to sleep, and that is dangerous
  says A sleeping shard does not look at its messages. If another shard
    sends one now, somebody has to wake ours. Otherwise the message
    just lies there.
  shows shards#S1

stop W4: It puts up a sign
  says The shard marks itself as sleeping. A sender that sees the sign
    knows that it has to wake the shard.
  shows C4
  how This one line is the sign.

stop W5: It makes sure that everybody sees the sign
  says One processor core can notice late what another one wrote. So the
    shard asks the system to bring all threads up to date. That is
    slow, but only the shard with nothing to do pays for it. The
    senders stay fast.
  shows C5
  how If another shard is doing the same right now, ours takes the sign
    down again and stays awake.

stop W6: One last look
  says A message may have come in just before the sign was up. Its sender
    saw no sign and woke nobody. So the shard looks once more.
  shows C6
  how `raced` is the case from the story. The sign goes down, and the shard
    stays awake.

stop W7: It asks everybody else
  says Messages are not the only work. The disk and the timers are asked
    as well. Each one makes sure that it will wake the shard, or says
    "stay awake, I have something".
  shows C7
  how If one of them says no, all those asked before are told that nobody
    sleeps.

stop W8: Now it can sleep
  says No message is waiting, and everybody will wake it. The shard sleeps
    and uses no processor time.
  shows C8
  how The shard stops at `wait_and_process_events` until something happens.

stop W9: Something happens
  says A message, the disk or a timer wakes the shard. It takes the sign
    down and looks for work again, as at the beginning.
  shows C9
  how All those that were asked before are told that the shard is awake.
```

## What if a message comes just then?

```walkthrough
stop V1: It comes before the sign is up
  says The sender sees no sign and wakes nobody. That is fine. The shard
    takes its last look, finds the message and stays awake.
  shows C6
  how `poll` finds the message, so the function says no to sleeping.

stop V2: It comes after the sign is up
  says From now on every sender sees the sign. It puts its message into
    the queue, takes the sign down itself and wakes the shard.
  shows C5
  how The plan "Run a function on another shard" tells the sender's side.
    It looks for the sign after every message it sends.

stop V3: And without the last look?
  says Then the first case goes wrong. The message lies there, the shard
    sleeps, and nobody wakes it.
  shows C8
  without C6
```
