# The peer-to-peer protocol

What two members exchange once they are connected and have proven their keys
([the rendezvous protocol](protocol-rendezvous.md)). It keeps a team's replica
the same on every member: the team log, the team documents, their released
versions, tombstones and pending transfers. The team log's own encoding and
replay are in [teamlog.md](teamlog.md); what the documents mean is in
[documents.md](documents.md).

Two rules frame everything:

- **Replication never crosses teams.** A session is for one team. A peer you
  share one team with gets nothing of another unless they are in it too.
- **Personal never takes part.** No Personal file enters an inventory; asking
  for its id gets the same answer as an id that does not exist.

## 1. Messages

One reliable, ordered data channel `kalka/1` per session. Each message is a
JSON object sent as a 4-byte big-endian length and the payload, in chunks of
at most 16 KiB.

| Message | Fields | Purpose |
|---|---|---|
| `hello`, `auth` | see the rendezvous protocol | The handshake; also the join (an `invite` in `hello`) |
| `team_sync` | `team`, `heads`, `digest` | Opens a session: the log heads and one digest over the inventory |
| `team_log` | `team`, `ops` | Log operations the other side is missing |
| `team_inv` | `team`, `items`, `snaps` | The inventory: one line per document, and the released versions kept |
| `team_want` | `team`, `ids`, `snaps` | The documents and versions wanted |
| `team_doc` | `team`, `kalka_id`, `filename`, `content` | One wanted document; empty content means unavailable |
| `team_snap` | `team`, `kalka_id`, `v`, `plan`, `content` | One wanted released version, the plan only |
| `keepalive` | — | At least every 10 s from a side busy applying what it received |
| `bye` | `reason`, `detail` | `done`, `not-member`, `invalid`, `proto`, `joined`, or a join refusal |

Limits: a message 16 MiB, a document 2 MiB, an entry body 64 KiB, a log line
8 KiB; one `team_want` names at most 200 documents and 200 versions (more are
fetched in another session at once). A session ends when both sides are done
or after 30 s of silence, counted from the last byte received. Unknown
message types are ignored.

## 2. A session

1. The initiator sends `team_sync`. When both log heads and both digests
   match, the session ends after one round trip.
2. Missing log operations go first (`team_log`). The responder merges the
   initiator's operations before it checks membership, so a member just added
   is admitted in the same session; a caller who is not a member after the
   merge gets `bye` `not-member`, the same answer as for a team not held.
3. Both sides send their inventories (`team_inv`).
4. Each side asks for what it wants (`team_want`): the initiator sends the
   documents the responder wants first, then receives its own; then the
   released versions follow as `team_snap`.
5. Each received document is merged (section 4) and written only if the
   merge changes the local file.

Rounds run at daemon start, when a member comes online, after a local change
(pushed to at most five members), and every ten minutes with jitter (at most
three members). Any member relays any team document it holds; no author or
owner needs to be online.

## 3. The inventory

**A document line** is its `kalka_id`, head version, the head's plan hash,
whether it is a tombstone, whether it is a pending transfer, and a digest over
its entries that verify against the team's keys (attested entries included).
A line is wanted when the document is not held, is a tombstone, has a higher
version, has different entries, or has the same version with another plan (a
dispute to learn about). Nothing is wanted for a document held as a
tombstone: a tombstone beats any older copy, and replication reads
`.kalka/tombstones/`, so an offer of an older copy is answered with the stub.

**A snapshot line** is `kalka_id`, `v` and `plan`, for each released version
kept that counts in its document's chain. A version is wanted when the local
chain counts that version with that plan and it is not kept, or when the
document itself is about to arrive. A received version is kept only when it
parses, hashes to the plan asked for, and the chain, after the documents of
the session were applied, counts it; otherwise it is dropped silently. A
moved document's versions replicate under its tombstone, so pins to the
source keep resolving.

## 4. What a receiver applies

**The team log** is the union of valid operations, replayed by the rules of
[teamlog.md](teamlog.md).

**Releases and the chain.** A `release` entry, `v<N> · plan:<hash> ·
owner:<email>`, makes version N official. The valid releases of a document
form a chain; version N+1 counts when its signer is the *expected signer*:

- the `owner` of an anchor with cut-off N, if there is one;
- otherwise the owner the release of version N names;
- for version 1 with no anchor at 0, the owner version 1 names.

An **anchor** is an effective `reassign-document` (cut-off its `after`) or an
effective `accept-transfer`: cut-off 0 for a copy, which starts a new chain,
and N for a move, whose `transfer` entry carries `v:N`, so the moved document
continues at N+1. An anchor restarts the chain: what lies below it cannot void
what stands above it, and anything above its cut-off signed by anyone else is
void. Two valid releases of one version are a dispute: neither counts until a
team owner reassigns the document.

**The plan** (frontmatter and body) is replaced when the chain's head names
the incoming plan and has a higher version than the local plan's release.
Unreleased local edits that would be replaced are kept in `.kalka/trash/`.

**Entries** are the union of both sides' valid entries, de-duplicated by id
and sorted by `(timestamp, id)`. An entry enters the replica only when its
signature verifies under a term of this team that bound its author, or it is
attested by an accepted transfer. The merge is idempotent and commutative and
never drops a valid entry; only a tombstone keeps just its releases.

## 5. What a receiver refuses

Nothing fails silently: a refused document is not written, the session goes
on, and the Team view lists the document with the reason.

- A document with no valid release, or whose chain does not lead to the
  incoming plan (the entries are taken, the plan is not).
- A release that changes the kind other than seed to blueprint, or renames a
  published domain.
- A void release: signed by someone other than the expected signer, above a
  tombstone, or above an anchor's cut-off by someone else.
- A pending transfer whose `transfer` entry does not verify against the
  destination's log, names another team, does not match the listed entries'
  `history`, or whose `v:N` is not the head of the carried releases
  (`version-mismatch`).
- A snapshot that does not parse, hashes to another plan, or is not counted by
  the chain.
- Any `team_*` message for a team the caller is not a member of: `bye`
  `not-member`.
