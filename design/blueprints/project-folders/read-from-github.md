---
kalka_parent: 09372c02-7e40-4ee1-bf21-e3f062af904f
repo: golbinski/kalka
base_sha: 8aa89f216e7315b05292204b8bc7f9c9d6429af2
---

# A project folder read from GitHub

## Context

Someone finds a gap in a public project with kalka and reports it as an issue. Its reader should see the trace with one click, without installing anything. And a person with kalka should not have to clone a repository to read its plans.

## Scope

A page on kalka's site that opens a folder of a repository from its address, and `kalka view` with such an address. Both show what `kalka view` shows of a local folder.

## Goals

```goals
goal AC1: A link opens the plans of a public repository in the browser,
    at the document and the step it names
  realizes parent#G5

goal AC2: The lines of code a step points at show beside it
  realizes parent#G5

goal AC3: A copied link shows the same in a year
  realizes parent#G5

goal AC4: When a folder cannot be read, the reader is told why and what to do
  realizes parent#G5

goal AC5: kalka view opens an address on GitHub, of a private repository too
    when gh is signed in
  realizes parent#G5
```

## Trace

```trace
lane business

step B1: Someone opens a link to a repository's plans, or gives kalka view the address
  realizes AC5
  next B2: it can be read
  next B5: it cannot
step B2: They see the plans, at the step the link names
  realizes AC1
  next B3
step B3: They read the code beside a step
  realizes AC2
  next B4
step B4: They pass on a link to what they see
  realizes AC3
step B5: They are told what is wrong and what to do
  realizes AC4

lane code

step C1: Take owner, name, ref and path from the address, and check each part
  realizes B1
  ref gh:internal/github/address.go#L121-L132
  ensures checked: every part is a name, a ref or a path and nothing else
  guards kalka.projects#only-checked-parts
  next C2
step C2: Ask GitHub for the commit and the folder's files, then read the Markdown ones
  realizes B1
  ref gh:internal/github/folder.go#L114-L142
  requires checked
  ensures read: the files are here, all of one commit
  guards kalka.projects#one-commit
  guards kalka.projects#left-out-is-named
  why the page asks with the browser's fetch, kalka view with gh or over HTTP; the rest is one
  next C3: they are there
  next C6: GitHub refuses, or nothing is there
step C3: Open the files as a project folder, and answer the web UI from it
  realizes B2
  ref gh:internal/core/project.go#L63-L82
  requires read
  guards kalka.projects#no-identity
  guards kalka.projects#writes-refused
  why in the page as on a loopback port, the same code answers
  next C4
step C4: Cut the lines a reference names out of the file at base_sha
  realizes B3
  ref gh:internal/github/lines.go#L67-L85
  guards kalka.projects#only-checked-parts
  next C5
step C5: Copy the address with the full commit as its ref
  realizes B4
  ref gh:web/src/Viewer.tsx#L21-L48
  guards kalka.projects#one-commit
step C6: Say in one sentence what failed, with a way on
  realizes B5
  ref gh:internal/github/folder.go#L66-L77
```

What the page may ask is not a step but a policy, which the browser enforces: the `Content-Security-Policy` in `web/page/index.html` keeps `kalka.projects#asks-only-github`.

## The parts

- `internal/github` reads a folder and the lines of a reference, through a client: the browser's `fetch`, `gh`, or HTTP as a visitor. `internal/ghref` reads what a `gh:` reference names; the GitHub plugin uses it too.
- `internal/api` answers the reads of the web UI. The daemon mounts it beside its own requests; the page has nothing else.
- `tools/site/view` is the program of the page. Go keeps its files in `web/page/memfs.ts`, in memory.
- `web/src/api.ts` has one place that sends requests and receives events. The page puts its own there.
- Peers, locks, autostart and updates are not part of a node that only reads: the network is given to the core from outside, and `internal/core/imports_test.go` keeps it so.

## Cases

- The branch moves while the files are read: every file is read at the one commit asked for first.
- Some files cannot be fetched: nothing is shown as if it were whole; the reader is told to try again.
- A document quotes HTML or a script: the page shows it as text, as the local page does.
- The page is opened again, or by someone else: nothing was kept, so it is read again.
- `kalka view` is stopped while it reads: the temporary folder is removed. Killed, it leaves the folder for the system to clear, and the next run makes its own.
- A branch is called `fix/holds`: GitHub does not know `fix`, so longer refs are tried, up to six.
- The address names one file: its folder is read, and the file is opened.
- GitHub never answers: after a minute the page says that it could not be reached.
- The browser cannot run WebAssembly, or kalka's program does not arrive: the page says so and links to the folder on GitHub.

## Out of scope

- Comparing a referenced file with the default branch: it costs requests, and GitHub gives a visitor few.
- `kalka check` with an address.
- Any other host than github.com in the page.

## Tests

`internal/github/github_test.go` reads from an imitated GitHub. `internal/cli/view_test.go` runs the command against one. `site/test/view.mjs` uses the built page in a browser and answers GitHub's requests itself.
