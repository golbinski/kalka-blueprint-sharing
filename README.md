# kalka

**Plans you can check before anyone writes code.**

A *blueprint* is a Markdown file that says what you are going to build and
why, written by a person or an agent. kalka adds a small language to it:
goals, invariants, the words of your domain, and the steps of the process
from the business down to the code. From what the file says, kalka works out
where the plan does not hold together. Your team reviews it before the work
starts, and the agent that does the work gets the context it needs.

**[Read the guide](https://golbinski.github.io/kalka/)**: what kalka finds, your first
plan in a few minutes, and every page with examples you can edit.

**[See it on real code](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar)**:
the plans of a real project, in your browser, with nothing to install.

**[Let a plan explain itself](https://golbinski.github.io/kalka/view/?repo=golbinski/kalka&path=samples/seastar#/walkthrough/sleep-when-idle.md/1)**:
why a thread can miss a message while it falls asleep, told in nine stops,
each with its code one click away.

*Kalka* is Polish for tracing paper.

> **Status:** pre-1.0. It runs on Windows, macOS and Linux. Until version 1
> the wire protocol and the file formats may change between releases
> without a migration.

## What it finds

This plan lets a library member know that a copy is kept for them:

````markdown
# Tell the next reader that a copy waits

```goals
goal G1: The first member in the queue knows that a copy is kept for them
```

```trace
lane business

step B1: A member returns a copy
  ensures returned: the loan is closed
  next B2
step B2: The first member in the queue is told
  requires returned
  ensures told: the member knows the copy is kept for them
  realizes G1

lane code

step C1: Close the loan
  realizes B1
  ref gh:src/loans/returns.py#L30-L77
  ensures returned
  next C2
step C2: Pick the first member in the queue
  realizes B2
  ref gh:src/holds/queue.py#L12-L40
  requires returned
```
````

Every step has its code, and it reads well. kalka marks step B2:

> **dropped** `told`: no step in code `ensures` it

The code picks the member, and nothing tells them. kalka compares names and
follows the arrows. It never guesses what a sentence means, so the same file
gives the same findings on every machine. A finding is for a person to
judge, and it never stops you from publishing or approving. The app shows it
on the step, and `kalka check` prints it.

A diagram like this takes a little practice to read, and the five things to
start with fit on half a page. [Read a trace](docs/guide/read-a-trace.md) has
them.

## What you can write

| Block | Says | kalka then finds, for example |
|---|---|---|
| `goals` | what the plan is to achieve, down to acceptance | a goal that nothing realizes |
| `trace` | the process, in lanes from the business to the code | a step missing below, steps in another order, a promise that no step keeps |
| `invariants` | what must always hold | an invariant that no step guards |
| `glossary` | what the words mean | a word used in place of the agreed term |

Plain Markdown without any block is a blueprint too: use as much of the
language as helps. Terms and invariants that several plans share live in
**domain documents** with versions of their own.
[docs/language.md](docs/language.md) has the whole language.

## Three ways to use it

- **In a repository.** `kalka check docs/plans` checks a folder of plans, on
  your machine or in CI, and `kalka view docs/plans` shows it in the app,
  read only. It needs no setup and no team, and review happens in your pull
  requests.
- **With an agent.** `kalka context <file>` prints the goals above a plan,
  the invariants that bind it, the terms it uses and what is missing.
  `kalka what-if <file>` lists questions that find what a plan forgot.
  `kalka agents connect claude` teaches the agents of Claude Code to write
  blueprints; Copilot CLI works too.
- **As a team, with no server that stores anything.** Teammates comment
  beside the text, the owner releases versions and approves one. Documents
  travel end to end encrypted between your machines, and the comments stay
  in the file.

[samples](samples/README.md) has plans of real projects to learn from.
kalka's own domains and plans are in [design](design): try
`kalka view design`.

## Sharing with your team

A plan is yours until you publish it. Then every teammate has a copy, and
comments on it beside the text. You edit it and release the next version.
[Create a team](docs/guide/team.md) is where to start.

*Needs you* lists what only you can move forward, across your teams: a
blueprint that became yours, an offer to decide on, comments you have not
read yet.

### Under the hood

- **Drop a file in a folder.** Your kalka folder has a `personal/` area
  that never leaves your machine, and one folder per team you belong to.
  Publishing a blueprint moves it from Personal into a team.
- **Every member holds a replica.** Team documents travel directly between
  members' machines over WebRTC, through whoever is online, so nobody has
  to be online for anyone else to read.
- **The owner changes the plan; everyone else adds entries.** Comments and
  deviations are signed entries in a `## Review log` at the end of the
  file. The owner edits the body with their own tools and *releases* a new
  version; unreleased edits do not travel.
- **Teams are signed logs.** Each team has a log of signed operations:
  members, owners, reassignments, transfer decisions. Every member replays
  it and reaches the same roster. There are two roles, team owner and
  member, and team owners can reassign any document.
- **The only server is a rendezvous point.** It introduces machines to
  each other and relays traffic when a direct connection fails. It keeps
  no state, sees no content (everything is end to end encrypted) and
  cannot impersonate anyone. Use the public PeerJS cloud to try kalka, or
  run `kalka-rendezvous` on your own host.

Also: **seeds** (ideas split off a growing plan into the team's
pre-backlog), **plan trees** (an epic's goals realized by its stories'
goals and their traces, with states kalka works out) and **transfers** of
documents between teams.

## Install

Download the installer or archive for your system from the
[releases](https://github.com/golbinski/kalka/releases)
page. [docs/install.md](docs/install.md) has the steps for each system.
Every release is built by CI from its tag, its checksums are signed, and
each file carries a build provenance attestation; [SECURITY.md](SECURITY.md)
shows how to check a download and how to report a vulnerability.

- **Desktop app:** a window plus a tray (or menu bar) icon. It starts at
  login and keeps syncing in the background.
- **Command line and headless:** every workflow of the app is also a
  command, with `--json` output. It runs on servers and in containers, and
  for agents ([docs/headless.md](docs/headless.md)).

## Quick start

**On your own:** [your first plan](docs/start/first-plan.md) needs the
`kalka` command and a text editor, and takes a few minutes.

**With a team:** [create a team](docs/guide/team.md), then
[publish and review](docs/guide/review.md) a plan and
[release and approve](docs/guide/release.md) it. In short:

```sh
kalka setup --email ewa@example.org --rendezvous peerjs-cloud --folder ~/blueprints
kalka team create lending
kalka team invite marek@example.org
kalka publish ~/blueprints/personal/hold-notice.md --team lending
```

`samples/` holds plans of four real projects and of an invented lending library, to see what kalka is good for and to try it with ([samples/README.md](samples/README.md)). kalka's own design is in [design](design/README.md).

## Documentation

kalka works in four layers, each with one home:

| Layer | What it is | Home |
|---|---|---|
| 1. Rendezvous protocol | How installations find each other, prove their keys, and what the server can and cannot learn | [docs/protocol-rendezvous.md](docs/protocol-rendezvous.md) |
| 2. Peer-to-peer protocol | What members exchange: the team log, sessions, inventories, the release chain, what a receiver refuses | [docs/peer-protocol.md](docs/peer-protocol.md), [docs/teamlog.md](docs/teamlog.md), [docs/peerjs.md](docs/peerjs.md) |
| 3. Documents | The `kalka_` keys, kinds, the one parent relation, the lifecycle, the review log's entries, the files on disk | [docs/documents.md](docs/documents.md) |
| 4. Business language | Terms, invariants, goals, traces, `for` blocks, knowledge paths, and the rules | [docs/language.md](docs/language.md), [docs/trace.md](docs/trace.md), [docs/rules.md](docs/rules.md) |

The specification holds the principles, the architecture, the app, the CLI and the threat model, and points to these homes.

| Document | What it covers |
|---|---|
| [specification.md](specification.md) | What kalka does and why: file format, ownership, trust, transport, teams, replication, UI, CLI, API, threat model, packaging |
| [docs/install.md](docs/install.md) | Installing on Windows, macOS and Linux |
| [SECURITY.md](SECURITY.md) | Reporting a vulnerability; what a release proves and how to check a download |
| [docs/headless.md](docs/headless.md) | Running without the desktop app, for servers and agents |
| [docs/rendezvous.md](docs/rendezvous.md) | Hosting `kalka-rendezvous`, with TURN and TLS |
| [docs/protocol-rendezvous.md](docs/protocol-rendezvous.md) | The rendezvous protocol: peer IDs, the handshake, invite tokens, the trust boundary |
| [docs/peer-protocol.md](docs/peer-protocol.md) | The peer-to-peer protocol: sessions, inventories, merging, refusals |
| [docs/documents.md](docs/documents.md) | Documents: keys, kinds, lifecycle, review log entries, files on disk |
| [docs/language.md](docs/language.md) | The kalka language: the syntax of goals, invariants, glossary and trace blocks |
| [docs/jira.md](docs/jira.md) | Linking blueprints to Jira issues, and exporting released versions |
| [docs/trace.md](docs/trace.md) | Trace blocks in full: semantics, validation, divergences |
| [docs/rules.md](docs/rules.md) | Every rule of `kalka check` |
| [docs/core-model.md](docs/core-model.md) | The language and the document graph as one formal model, for people who change the rules |
| [docs/release-model.md](docs/release-model.md) | Which released versions count, who is next, and approval, as a formal model |
| [docs/session-model.md](docs/session-model.md) | Connections and sessions between members as a model, with what is checked and how |
| [docs/agents.md](docs/agents.md) | Connecting Claude Code and Copilot CLI |
| [docs/writing-blueprints.md](docs/writing-blueprints.md) | What a useful blueprint contains, part by part, and why |
| [docs/what-if.md](docs/what-if.md) | The questions to ask of each step of a trace, and what kalka says beside them |
| [docs/errors.md](docs/errors.md) | Diagnostics, their severities, command error kinds and exit codes |
| [docs/decisions.md](docs/decisions.md) | What was decided, and why |
| [docs/teamlog.md](docs/teamlog.md) | The team log's encoding and replay rules |
| [docs/peerjs.md](docs/peerjs.md) | How the PeerJS servers behave where kalka depends on it |
| [samples/README.md](samples/README.md) | Samples: four real projects and an invented lending library |
| [testdata/samples/README.md](testdata/samples/README.md) | Documents for trying the whole app by hand |

## For agents

- `kalka agents connect claude` (or `copilot`) gives your agents the
  **agent guide**, and each update of kalka updates it
  ([docs/agents.md](docs/agents.md)).
- `kalka context <file>` prints what an agent needs before working on a
  document: the goals and invariants of every plan node above it, and the
  terms and invariants of every domain node it rests on.
- `kalka graph <file>` prints the same documents, and the document's
  children, as a graph with what needs attention; the *Graph* tab shows
  it in the app.
- Every command takes `--json`, and errors carry a stable `kind`.
  `kalka waiting --json` is what an agent polls.
- An agent that is not acting for the owner adds entries
  (`kalka comment`, `--kind deviation`) instead of editing the body.

## Plugins

A link such as `[handler](gh:src/upload/handlers.py#L40-L120)` is a
*reference*. A plugin named `kalka-plugin-<scheme>` resolves it, with the
reader's own credentials, into a snippet shown beside the text. Resolved
content is never written into the file or sent to anyone. kalka ships
`kalka-plugin-gh` for GitHub; the protocol is in the specification (§10).

*Settings → Plugins* lists the installed plugins, where each was found, and
whether it is set up; a plugin that needs credentials is set up there, or
with `kalka plugins` and `kalka plugin set`. kalka only passes what you enter
to the plugin, which stores it where it always has (the system's credential
store, for Jira); kalka itself keeps none of it.

The repository and commit come from the blueprint's frontmatter (`repo`,
`base_sha`). A plan that spans several repositories names the others under
`repos:` and picks one per link: `[form](gh:web:src/upload/Form.tsx#L10-L60)`.

### Jira

`kalka_issue: jira:DEV-123` in the frontmatter names the issue a blueprint
addresses. With Jira set up (*Settings → Plugins*, or `kalka plugin set
jira`), the document shows the
issue's title, status and parents, the Blueprints list groups by parent or
status, and the released version can be exported to the issue (attachment
and comment), after which the blueprint can be archived. Setup and limits:
[docs/jira.md](docs/jira.md).

## Building from source

You need Go (the version in `go.mod`) and Node.js 24. The desktop app also
needs a C toolchain on macOS and Linux, and on Linux the GTK 4 and
WebKitGTK 6.0 development packages (`libgtk-4-dev`,
`libwebkitgtk-6.0-dev`).

```sh
make web          # build the web UI into internal/ui/dist (embedded in the binary)
make build        # kalka and the plugins (kalka-plugin-gh, kalka-plugin-jira)
make desktop      # kalka-desktop, the desktop shell, for this system
make rendezvous   # kalka-rendezvous
make test         # web tests, then go test -race ./...
make site         # the documentation site, into site/dist; make site-test tries it in a browser
make release VERSION=x.y.z   # every artifact this system can build, into dist/
```

The desktop shell is behind the `desktop` build tag, so `go build ./...`
and `go test ./...` never need its toolchain. Its tests run with
`go test -tags desktop ./cmd/kalka-desktop ./internal/desktop`. Tests
that reach the public PeerJS cloud or GitHub are off unless
`KALKA_CLOUD_TEST=1` or `KALKA_GH_LIVE=1` is set.

CI ([.github/workflows/ci.yml](.github/workflows/ci.yml)) runs the web
checks, `go vet` for every system, `govulncheck`, and the tests with the
race detector on Linux, macOS and Windows. A `v*` tag builds the release
as a draft, signs its checksums, attests its provenance and publishes it
([SECURITY.md](SECURITY.md)), and then the documentation site for it.

### Layout

| Path | What |
|---|---|
| `cmd/kalka` | The CLI and headless daemon: one static binary, no cgo |
| `cmd/kalka-desktop` | The desktop shell (Wails v3): window, tray, notifications |
| `cmd/kalka-rendezvous` | The rendezvous server: PeerJS-compatible signaling and TURN |
| `cmd/kalka-plugin-gh` | The GitHub reference plugin |
| `cmd/kalka-plugin-jira` | The Jira plugin: issue metadata and export |
| `internal/blueprint`, `internal/merge` | The file format, signed entries, releases and merging |
| `internal/teamlog` | Team logs: operations, replay, invites |
| `internal/core` | The node: teams, replication, ownership, transfers, seeds, domains |
| `internal/check`, `internal/rules` | `kalka check`, `context` and `graph`; the rule registry |
| `internal/docfolder` | Documents and released versions read from folders, for the checker |
| `internal/resolve` | What the reader's plugins said about references and issues |
| `internal/agents`, `skills` | The connection to Claude Code and Copilot CLI; the agent guide and the review skill |
| `internal/update` | Updates from GitHub releases, verified against the signed checksums |
| `internal/api` | What the page asks about documents: read only, no port and no network, so it runs in a browser too |
| `internal/github`, `internal/ghref`, `internal/ghcli` | Reading a folder and lines of code from GitHub; what a `gh:` reference names; the `gh` program |
| `internal/daemon`, `internal/cli` | The local HTTP API and the commands |
| `internal/transport`, `internal/rtc`, `internal/peerjs`, `internal/rendezvous` | The protocol between peers, the WebRTC that carries it, signaling and the server side |
| `web` | The web UI (React, TypeScript), served by the daemon; `web/page` is kalka view in the browser, with `tools/site/view` as its Go side |
| `docs/start`, `docs/guide`, `site` | The guide's pages; the documentation site around them (Starlight) |
| `internal/site`, `tools/site` | The site's list of pages and its live examples; the program that writes its content from `docs` |
| `tools/release`, `tools/sign`, `tools/winicon` | The reproducible release build; signing `SHA256SUMS` with the release key; the Windows icon resources of the desktop app |
| `samples`, `testdata` | Samples for users; documents and golden files for the tests |

## License

[Apache License 2.0](LICENSE); see also [NOTICE](NOTICE).
