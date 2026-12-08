# Documents: the administrative layer

This is the home of everything kalka itself records about a document: the
`kalka_` keys, the kinds, the one relation between documents, the life of a
document from note to tombstone, the review log's entry kinds, and where it
all lies on disk. What a document *says* — terms, invariants, goals, `for`
blocks — is the business language, in [language.md](language.md). How it
travels between members is the [peer-to-peer protocol](peer-protocol.md).

The boundary: a document's prose and typed blocks are written by people with
any editor; everything here is written by kalka, through a command or an app
control. A hand edit of a `kalka_` key is flagged and not released.

## 1. The `kalka_` keys

Frontmatter is YAML between `---` lines. kalka gives meaning only to keys with
the `kalka_` prefix; every other key passes through untouched, byte for byte,
and travels with the file. A team document's keys are part of its plan, so
each release signs them through its `plan:` hash; a Personal document's keys
are signed by nothing.

| Key | Shape | Kinds | Personal | Set by | A receiver checks |
|---|---|---|---|---|---|
| `kalka_id` | UUID v4 | all | no (written on publish) | publish, seed, transfer, founding a subdomain | It cannot change: a document is asked for by it |
| `kalka_owner` | email (canonical: ASCII lower case) | all | no | publish; `handoff`; the new owner's release after `reassign` or an accepted transfer | The release chain names the owner; a release by anyone else is void |
| `kalka_team` | team name | all | no | publish, transfer, founding | The file lies in that team's folder |
| `kalka_kind` | `blueprint`, `seed`, `domain` | all | yes | `seed`, `promote`; `track`, publish (*Track…*, *Publish to team…*) | A release changing the kind other than seed → blueprint is refused |
| `kalka_parent` | a plan node's `kalka_id`, or domain pins `<team>/<domain>@v<N>` (one, or a list) | blueprint, seed, domain | yes | `meta --parent`, *Properties…*, `track`, publish | Nothing: it is content of the plan |
| `kalka_domain` | dotted name, `library.loans` | domain only | yes | `track --name`, publish, founding | A release renaming a published domain is refused |
| `kalka_version` | positive integer | all | no | every release | Must match the release |
| `kalka_created` | RFC 3339 UTC | seed | no | `seed` | — |
| `kalka_reference` | `kalka-blueprint@v<N>` | blueprint | yes | `meta --reference`, *Properties…* | — |
| `kalka_issue` | `<scheme>:<payload>` | blueprint, seed | yes | `meta --issue`, *Properties…* | — |
| `kalka_archived` | RFC 3339 UTC | all | no | `archive`, *Archive* | — |
| `kalka_moved_to` | `<team>/<kalka_id>` | all, on a tombstone stub | no | `move` | Only with the move's release |

- **Personal holds intent, never identity.** In Personal a document may carry
  `kalka_kind`, `kalka_parent`, `kalka_domain`, `kalka_reference` and
  `kalka_issue`. The identity keys are written when it is published. The one
  exception is a subdomain just founded: it waits in Personal with the
  `kalka_id`, `kalka_team` and `kalka_owner` its founding answer named, and
  publishing it keeps them.
- **Hand edits.** A `kalka_` key that differs from the released version's
  snapshot is a hand edit: the document view offers *Undo* (`kalka meta
  --undo`) and a release is refused (`kalka-key-edited`). `kalka_version`,
  `kalka_owner` and `kalka_team` are written by the release itself.
- Not keys: whether a document is deleted (its tombstone release decides),
  approved (its `approved` entries decide), or adopted (the domain's
  `decision` entries decide).

## 2. Kinds and the one graph

| Kind | What it is | Becomes |
|---|---|---|
| `blueprint` (the default) | A plan: an epic, a story, or a top-level plan | — |
| `seed` | An idea split off a growing team document, kept small | a blueprint, by `promote` |
| `domain` | A node of a domain tree: shared words and invariants | never another kind; never renamed |

**One relation.** `kalka_parent` is the only link between documents:

- A **top-level blueprint** names the domain nodes it rests on:
  `kalka_parent: platform/library.loans@v4`, or a list.
- A **story** names its epic's `kalka_id`, and takes its epic's domains.
  Naming pins of its own is `P013`; two plan parents `P014`.
- A **domain node** names its parent node's version:
  `kalka_parent: platform/library@v2`. A root has none.

Nodes are named `<team>/<domain>`, so a tree spans teams: a domain team holds
the root, product teams hold subdomains below it. A document's *knowledge
path* is every node from its pins up to the roots, then the plan nodes above
it; what it may use is described in [language.md](language.md#9-knowledge-paths).

A blueprint's own terms and invariants, those in blocks without `for`, form
an implicit subdomain below its path: they hold for its work only and die
with the plan. What it means for a domain is written in `for` blocks, and
reaches the domain by adoption (section 4).

## 3. Lifecycle

```mermaid
stateDiagram-v2
    direction LR
    Note: Personal note
    Tracked: Personal, tracked
    Live: Team document vN
    Edited: Unreleased edits
    Approved: Approved vN
    Archived: Archived (in archive/)
    Tomb: Tombstone
    Seed: Seed
    Note --> Tracked: kalka track / Track…
    Tracked --> Live: kalka publish / Publish to team…
    Note --> Live: kalka publish --as
    Live --> Edited: edit the file
    Edited --> Live: kalka release / Release vN+1
    Live --> Approved: kalka approve / Approve vN
    Edited --> Approved: kalka approve (releases first)
    Approved --> Edited: edit the file
    Live --> Seed: kalka seed / Split off a seed… (a new document)
    Seed --> Live: kalka promote
    Live --> Archived: kalka archive
    Archived --> Live: kalka archive --undo
    Live --> Tomb: kalka delete / Delete for the team
    Live --> Tomb: kalka move (the source)
```

- **Ownership** moves along the same states: `handoff` is a release naming
  another owner; `reassign` is a team owner's signed log operation that
  restarts the release chain.
- **Copies and moves** (`kalka copy`, `kalka move`) create a new document in
  the destination with a new `kalka_id`; a move leaves a tombstone with
  `kalka_moved_to`, and a moved document continues its version numbers.
- **Proposals** live on a domain document and have their own states:

```mermaid
stateDiagram-v2
    direction LR
    Open: Open
    Superseded: Superseded
    Decided: Decided
    Stamped: Stamped in vN
    [*] --> Open: kalka approve (a for block) / kalka propose
    Open --> Superseded: the source proposes again
    Open --> Decided: kalka adopt / Decide…
    Decided --> Stamped: the next domain release
```

A proposal is *resolved* when superseded, declined, or stamped. A domain with
one not resolved does not move (`open-proposals`). A request to found a
subdomain is decided by `kalka found` and resolved at once: the new document
stamps its items with its own first release.

## 4. The review log

The log is the section `## Review log`. Entries are appended, never edited;
each is signed by its author's key under a term of the team log that bound
it, and identified by a hash of its content. The kinds:

| Kind | Written by | Counts when |
|---|---|---|
| `comment`, `deviation` | anyone, `kalka comment` | Its signature verifies under a term of this team |
| `release` | the owner, on publish, release, approve over edits, handoff, promote, delete, move | It is the expected signer's release of the next version in the chain |
| `approved` | the owner, `kalka approve` | It cites a release that counts, by its owner |
| `budded` | `kalka seed` | Signed; links the seed it names |
| `transfer`, `transfer-withdrawn` | the actor of a copy or a move | The destination's log accepts the transfer |
| `exported` | `kalka export` | Signed; a line in the version history |
| `proposal` | approving a blueprint, `kalka propose` | Signed; a domain document's log, or for a founding request the log the target team replicates |
| `decision` | the domain owner (`kalka adopt`), or an owner of the target team (`kalka found`) | It answers a proposal held, its author is the owner the cited release names (or a team owner, for a founding), and it is the first such |

`proposal` and `decision`, like `release` and `approved`, are written only by
kalka: `kalka comment` and the comment box refuse them. Every state above is
computed from the entries that count, by the same function on every member,
so the order entries arrive in changes nothing.

## 5. On disk

```
<folder>/
  personal/                  Personal: never replicated
  <team>/
    <team>-team.log          the signed team log
    *.md                     team documents, at any depth (found by kalka_id)
    archive/                 archived documents (moved back on unarchive)
    .kalka/
      snapshots/             released versions, the plan only:
        <kalka_id>.zip         one archive per document, v<N>.md inside (default)
        <kalka_id>/v<N>.md     or plain files; both are read, even mixed
      tombstones/<kalka_id>.md the stub of a deleted or moved document
      incoming/<kalka_id>.md  pending transfers into the team
      trash/                  last copies and displaced edits
```

- Location decides scope: a document belongs to the team whose folder it lies
  in, or to Personal.
- Within a team folder files may be moved into subfolders freely, except that
  kalka moves an archived document into `archive/` and back out on unarchive.
- Snapshots are never indexed, listed or linked as documents.
