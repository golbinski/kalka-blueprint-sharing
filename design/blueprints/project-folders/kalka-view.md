---
kalka_parent: 09372c02-7e40-4ee1-bf21-e3f062af904f
repo: golbinski/kalka
base_sha: 8aa89f216e7315b05292204b8bc7f9c9d6429af2
---

# kalka view: a project folder in the browser

## Scope

The `kalka view [<folder>]` command, the read-only node it opens and the page it serves. Opening a project from the app is `open-from-app.md`; one on GitHub is `read-from-github.md`.

## Goals

```goals
goal AC1: In a fresh clone with no kalka set up, kalka view design opens the browser
    on the folder's domains and blueprints
  realizes parent#G1

goal AC2: A README or changelog beside the plans is not listed
  realizes parent#G1

goal AC3: A comment, an approval or any other change sent to the page is refused as read-only,
    and the message says to change the file and review it in a pull request
  realizes parent#G3

goal AC4: The page shows no comment box, approval, publishing, members or sync
  realizes parent#G3
```

## Trace

```trace
lane business

step B1: A person runs kalka view in a clone of the repository
  next B2
step B2: The browser shows the folder's plans with their checks, glossary, graph and traces
  realizes AC1
  realizes AC2
  realizes AC4
  next B3
step B3: A change sent anyway is refused, with where to make it instead
  realizes AC3

lane code

step C1: Serve the folder on its own, or through the daemon when one answers
  realizes B1
  ref gh:internal/cli/view.go#L27-L78
  next C2
step C2: Open a node with a key held in memory, no teams and no network
  realizes B2
  ref gh:internal/core/project.go#L63-L82
  guards kalka.projects#no-identity
  next C3
step C3: List only the files with a kalka key or a typed block
  realizes B2
  ref gh:internal/core/scope.go#L211-L225
  guards kalka.projects#kalka-documents-only
  next C4
step C4: Keep no read marks, here or in the folder
  realizes B2
  ref gh:internal/core/read.go#L98-L101
  guards kalka.projects#reads-only
  next C5
step C5: Refuse every request but a read and opening a link
  realizes B3
  ref gh:internal/api/reads.go#L60-L70
  guards kalka.projects#writes-refused
```

## Tests

`TestProjectFolder` in `internal/daemon/project_test.go` opens a copy of the library samples with a README beside them, and checks the listing, the reader role, a refused comment and that the folder is unchanged.
