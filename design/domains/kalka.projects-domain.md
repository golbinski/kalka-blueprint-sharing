---
kalka_kind: domain
kalka_domain: kalka.projects
kalka_parent: kalka
---

# Project folders

Documents kept with the code, usually a folder in a repository on this machine or on GitHub, which the repository shares and pull requests review. kalka only reads them: the same checks, glossary, plan graph and traces as for a team, with none of a team's identity, sync, comments or approvals. Specification 14.1 describes it in full.

This folder is one: `kalka view design` shows it. A folder on GitHub can be read without a clone, with `kalka view <address>` or in kalka view in the browser, where kalka itself runs in the page.

## Glossary

```glossary
term project folder: A folder of documents read with kalka and shared by something else, such as a repository
  form project folders
  alias repo folder

term pull request: The repository's review of a change, where a project folder's documents are reviewed
  form pull requests
  alias PR
  alias PRs

term source: The repository, path and commit a project folder on GitHub was read from

term reader: The role of every document of a project folder: read here, never written
```

Words of the root that need a team, such as owner, member, comment and approval, have no meaning in a project folder: its documents carry no review log, and the repository's history is their history.

## Invariants

```invariants
invariant reads-only: kalka writes nothing into a project folder
  why the repository decides what is in it, through commits and pull requests

invariant writes-refused: Every action that would change a document of a project folder is refused as read-only, saying where to change it instead

invariant no-identity: Reading a project folder needs no email, key or team, and nothing but the folder itself: no network when it is on this machine
  why anyone who has the repository, or a link to it, should read its plans at once

invariant history-is-git: kalka keeps no versions of a project folder's documents; the repository's history is theirs, and a version someone wrote by hand is only read
  why two version histories of one file drift apart the first time someone forgets to bump one

invariant only-checked-parts: An address kalka asks for is built only from an owner, a name, a ref and a path that were checked first
  why whoever wrote the link, or the document, chose them

invariant one-commit: The files of a folder on GitHub are all read at one commit, and the page names it
  why plans of two moments, or a link that shows something else tomorrow, mislead whoever judges them

invariant left-out-is-named: Files left out of a folder on GitHub, because it holds too many or one is too large, are named to the reader
  why a plan that is missing without a word looks as if it did not exist

invariant asks-only-github: The page in the browser asks nobody but GitHub, and sends nothing it reads to anyone
  why people open plans of their own work with it

invariant kalka-documents-only: A project folder lists only kalka's documents: a file with a kalka key or a typed block
  why a repository's README and changelog are not plans
```
