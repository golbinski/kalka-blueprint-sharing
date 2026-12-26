# Decisions

Why kalka is as it is. Numbers in brackets are sections of the [specification](../specification.md), which says how it is.

## Design notes

Choices that are not obvious from the rules alone, and why they were made.

1. **Only the owner changes the plan; everyone else adds entries.** A rule such as "a reply must extend the file it answers" does not survive two reviewers: once the owner merges one reviewer's comments, the file is no longer a prefix of the other's reply (7, 20.4).
2. **The rendezvous server binds no email to a key.** That would give it state, and it is impossible on a stock PeerJS server or the public cloud. Trust rests on team logs (8).
3. **`kalka` writes a few frontmatter keys.** A blueprint needs an identity that survives renaming, an owner and a team. This is the one exception to "the tool does not author blueprints" (6.2).
4. **Entry ids are content hashes.** They give de-duplication and corruption detection; signatures add authorship (6.5). Signatures cover the full digest: the 12-hex id is short enough to be matched by brute force.
5. **Timestamps order the log.** Clock skew can reorder entries slightly; it cannot lose them.
6. **Three settings stay three.** ICE configuration is discovered from the rendezvous server (9.4); teams are created and joined, not configured (5).
7. **The public PeerJS cloud is for trying kalka out.** It provides a TURN server, but has no SLA, and any holder of a public key can claim that key's id there (9.7).
8. **Presence has no directory.** PeerJS servers do not list peers; presence is learned from probes and replication (9.3).
9. **One device per identity.** A second device is a second identity (1).
10. **The UI renders hostile input.** A received blueprint is untrusted Markdown shown by a page that can write files, so sanitization and the hardening of the local API are requirements, not polish (11.2, 13).
11. **No offline queue on a server.** Team documents travel through whichever members are online (20.3).
12. **Workflow-agnostic.** The core interprets the frontmatter keys of 6.2 and one section heading; everything else in the file is pass-through.
13. **Trace blocks (6.10).** Blueprints explained at business level are hard to tie back to code, and the details lost in that translation are the ones that matter for implementation. A trace block holds both views as flows and links them; `kalka` computes where they diverge instead of trusting the author to say so. The language is line-oriented, one value per line with no quoting (6.14), because the common failures of YAML, a text cut at a comma in a flow mapping, a colon that turns a text into a mapping, or a misspelt key silently ignored, make the tool state something false about the code; v1 was a restricted YAML and showed those failures in practice. Loops are written as `back` edges so that "comes before" is a partial order the classes can rely on. The format is named once, in the frontmatter (`kalka_format`), so a later one may change the syntax entirely.
14. **Unparsed log content moves with the entry before it.** "Preserved in place" and "rewritten in canonical order" cannot both hold literally (6.4).
15. **A key-derived peer id does not stop posing on a stock server:** any holder of the public key can register it. Channel binding prevents posing; on `kalka-rendezvous` a proof of the key also prevents squatting (8.3, 9.2, 9.6).
16. **Team documents carry signed releases,** so whoever relays a document does not matter (20.4). Judging "body edits only by the owner" by the sender would refuse every relay.
17. **"Removal wins; the senior owner wins a mutual removal."** A rule like "the lower hash wins" would let a removed owner undo the removal by back-dating an operation and grinding its hash (19.4).
18. **Team owners act by taking a document over** (7.4). Letting a team owner do anything a document owner can would let two people sign one version and make disputes ordinary.
19. **A reassignment cites the version its signer saw.** A release names the reassignment it follows, but not the other way round: document releases are not in the team log's graph, so "releases not causally before a reassignment" cannot be decided; everything above the cited version that does not follow from the reassignment is void, and every reassignment is an anchor (7.3, 20.4).
20. **Location decides what replicates** (14). Choosing documents by the `kalka_team:` name anywhere in the folder would let two teams with one name leak into each other.
21. **Countersigned history is attested, not verified.** The destination of a transfer cannot check source signatures; the badge says who vouches (20.7, 21).

### Residual risks

- **Security review.** An organisation may want to sign off a tool that moves design documents between machines over WebRTC, even though nothing is stored centrally. Hosting `kalka-rendezvous` on its own infrastructure is the mitigating position.
- **Networks that block WebRTC entirely.** TURN over TLS/443 covers most; some proxies will still defeat it.
- **Other writers of the same file.** Agents or editors may modify a blueprint while it sits in the folder. `kalka` tolerates this by construction (pass-through frontmatter, unparsed log content preserved, re-read before write), and stray plan edits never travel (7.5).
- **Team log rules are hard to change later.** Logs created under one rule set must replay the same way forever. Each operation carries a rule version (19.1), and no real team should be created before the harness passes for the current version.
- **Rendezvous load from replication.** Gossip with a small fan-out and a digest that ends idle sessions in one round trip keep it low (20.3).
- **A move can hang** until the person who started it is online after the accept (20.7).

## Decisions

Decisions taken where the design left a choice, with the reason.

1. **Blocking diagnostics refuse a publish.** A `blocking` diagnostic means the file cannot be signed or merged safely, so Publish, Release, transfers, a change of owner and splitting off a seed refuse it. Every other error, including trace, invariant and glossary errors, is shown before Publish and Release with a confirmation and never blocks (6.17).
2. **Trace errors count in `kalka check`.** A trace block with errors makes `kalka check` exit 1, like any other error. Divergences are not diagnostics: they are review questions, listed per block in `--json`.
3. **No signature counts in `check`.** Whether a signature verifies depends on the keys a machine holds, not on the file, so `check` does not report it; the app shows each entry's signature.
4. **One "can't check" per document.** When the referenced domain version is not held, a single unchecked diagnostic (`domain-not-here`, DOC24) names the version and the rules not run, instead of one per reference.
5. **Snapshots first, then a live file.** A domain version is read from its snapshot (6.19); the live domain document is used when it holds that release's plan, or, with no release entries at all, when its `kalka_version:` matches, so a repository holding only the live file can be checked in CI (12.4).
6. **No check of a term's context against the Scope section.** Reading the Scope section would mean interpreting prose, which 6.14 rules out. A later version may add a typed `scope` key.
7. **Invariant ids are free-form** like trace node ids, with `I1`, `I2`… advised, so a team can keep ids it already uses. They share one set of names with the document's goals, trace steps, conditions, stops and terms, so a clash is an error (`name-used-twice`, MODEL01).
8. **Prose is never coverage.** A goal, invariant or step named in prose is linked and hovers like any reference, but claims, guards and realizes nothing; only typed blocks do (6.14).
9. **Glossary matching in the browser.** The app links terms in the rendered page with its own matcher; `kalka check` uses the Go matcher. Both are run over the same corpus (`testdata/glossary/corpus.json`) in the Go and the web tests, which must give the same matches.
10. **Doctor exit codes** follow `check`: 0 ok, 2 warnings only, 1 a failure.
11. **The page computes no diagnostic.** It shows the daemon's `problems`. Two other pieces of logic the page had of its own are settled: a release entry is read by the core and sent parsed (`release` on an entry, 13), and what counts as a plugin reference in a link (10.1) is checked by both sides against one corpus (`testdata/refs/corpus.json`). Turning a typed team name into a name (19.2) stays in the page as a preview; the daemon validates the result.

12. **A plan answers only for what it writes.** Its own invariants, the ones its steps guard, and its `for` items; a domain invariant it merely mentions is not its concern, and there is no keyword to declare one.
13. **`guards` resolves as every invariant reference does.** It names domain invariants as `<domain>#<id>` against the versions on the domain path; a domain document may name its own invariants with or without its domain name.
14. **A reference wins over a term.** Where an invariant reference such as `delivery#I3` contains a glossary term, the page links the reference.
15. **One broken line does not hide a block.** In a goals, invariants or glossary block a line with an error is reported and skipped, and so is the later of two entries with one name; the others are read. A trace block with an error is not read at all and is shown as code: a flow with a step missing would be drawn wrong.
16. **`alias-in-new-version` (DOC29) and `invariant-gone-in-newer` (DOC28) at release list each blueprint once per word or invariant.** They are notes for the owner and never stop the release.
17. **Doctor has a `skip` state.** A check that cannot run because an earlier one failed says so instead of failing twice; it does not change the exit code.
18. **No doctor check for a start-at-login setting.** kalka keeps no such setting apart from the system's entry (22.2), so doctor reports an entry it cannot read or that runs a missing program, never one that is merely off.
19. **Samples go to `personal/samples/` and are never overwritten.** Seeding twice adds only what is missing, so a sample someone edited stays as they left it, and Personal's own files are never touched. The `README.md` of a sample is not copied: in Personal every Markdown file is listed as a blueprint, so each would show as a plan.
20. **The installer asks for the samples, the daemon adds them.** The installer runs before setup, when there is no folder yet; `kalka samples` then leaves a request in the configuration folder that the daemon honours at its first start after setup.
21. **The server changes live, and is checked first.** Settings and `kalka settings --rendezvous` switch the rendezvous of a running kalka without a restart: `config.yaml` is saved with only the rendezvous changed and the network loops restart on the new server. The new server is asked to answer before the switch unless forced, so a typing mistake does not take kalka offline. The key id is the same on any server, so no re-invite is needed: teammates reach you once they use the same server.
22. **The email stays a setup setting.** It is bound to the key in the team logs, so changing it means teammates must invite you again; the folder is where the data is. Both change with `kalka setup`, not live.
23. **Open invites are not rewritten.** An invite carries the rendezvous of its inviter (19.7), so after a switch the open ones name the old server and the join check refuses them (`rendezvous-mismatch`); the owner creates new ones. A join still in progress waits for an owner who may still be on the old server and completes once they move too.

24. **Archive is its own key.** `kalka_archived: <time>` leaves `kalka_kind` alone, so unarchiving a seed gives back a seed, and the time says when. It is a plan edit, released by the owner like any other, so it replicates and is signed; a team owner takes the document over first (7.4), as for any release. It is refused over unreleased edits, which would otherwise be released unseen.
25. **Export needs no take-over.** It appends an entry and leaves the plan alone, so a team owner exports a document someone else owns as is; the entry names who exported.
26. **"Unknown scheme" is a fixed list.** `issue-plugin-unknown` (DOC14) compares the scheme with the plugins kalka ships (`jira`), not with what is installed, so `kalka check` gives the same answer on every machine.
27. **Accepted deviations are those a release took up.** The summary lists the deviation entries named in a valid release's `incorporates` (6.12), since that is the one place the plan's owner said a deviation was accepted.
28. **The cache survives restarts.** `issue-cache.json` in the config directory holds the last answers, so a restart offline still shows titles "as of" their time. It is per installation, like `read.json`.
29. **A whole-batch failure keeps what was cached;** an item the tracker answered `ok: false` (deleted, no access) replaces it, so a lost permission is shown, not hidden behind old data.
30. **The export entry follows the tracker.** It is appended only after the plugin succeeded; if writing it fails, the error says that the issue was updated, so the next export (with no `previous`) writes a new attachment and comment rather than losing track silently.
31. **Jira: new attachment first.** The plugin uploads the new attachment, writes or edits the comment, and only then deletes the previous attachment; a failure on the way removes what it added. One site per user; Data Center gets a plain Markdown comment and its hierarchy is sub-tasks only.
32. **Plugin settings are a capability within protocol 2.** A plugin declares `settings`; one that does not is used as before. No protocol bump: an older kalka ignores the capability, and a newer plugin's unknown field kinds make the form read-only, not broken (10.6).
33. **kalka stores no plugin setting.** The plugin keeps its values where it did (the credential store, its own file, another tool's login); kalka is the interface, not the storage. A token may be entered in the app: it goes once in a `PUT` body on loopback to the plugin's stdin, and never comes back.
34. **No interactive logins in the protocol.** A plugin that relies on another tool's login (gh) gives a hint with a command, which kalka shows and never runs.
35. **Plugins are keyed by scheme.** The first executable found for a scheme serves it; the others are listed as shadowed, so the person sees which program asks for a token.
36. **`set` and `clear` run the plugin, then tell the daemon.** The secret then crosses no socket from the CLI; the daemon is told with `refresh` and the CLI warns when the daemon sees the plugin otherwise (another `PATH`, no credential store in its session).
37. **A login change drops what it fetched.** Issue metadata and references of the scheme are deleted, not marked stale, when its settings change or are cleared, and a fetch in flight across the change stores nothing: a cached title must not outlive the login that fetched it.
38. **Not set up is fine for doctor.** Both shipped plugins are installed everywhere; a person who does not use Jira gets `ok`, not a warning.
39. **The Jira terminal commands are gone.** `kalka-plugin-jira login`, `logout` and `status` are replaced by Settings and `kalka plugin set|settings|clear jira`; the plugin's own command line only prints how to set it up.
40. **Plugins are optional in the Windows installer.** Not everyone uses every tracker, and a program nobody uses need not be on the machine. The choice is the installer's, kept where its uninstall entry is, so a silent update cannot bring back a plugin the user removed. The macOS bundle and the Linux archives keep every plugin: they have no installer to ask, and an unused plugin does nothing until set up.

41. **Approval holds while the body is unchanged.** It is computed from the body hash (`rev`) of the latest counting release, so a handoff, a reassignment, an archive or a new pin, which change only frontmatter, keep it, and every peer computes the same state from the same released file. Local unreleased edits do not count: they have their own badge.
42. **Approve may release unreleased edits,** unlike Archive (decision 24): approving them is the point, and the dialog is the release dialog with the open items in it, behind one confirmation.
43. **Tracker status never enters CLI output.** It is the reader's (principle 9): shown in the app from the reader's cache, through the API, never in `kalka graph --json` or `kalka context`, so their output depends on the files alone and stays byte-for-byte deterministic.
44. **Each document is approved on its own.** Approving a plan node says nothing about its children: no cascade, no roll-up, no "epic fully approved". Anything derived across documents would be progress tracking by another name.
45. **Comments after approval get no special treatment.** The approval line in the version history places them in time, and the "on vN" badge covers the rest. A special marker would imply someone must act on it, which fails the feature test (principle 11).
46. **No delivered states.** kalka records no delivery: there is no close step and no *ready* or *delivered* state. A status someone must keep current fails principle 11; progress lives in the tracker, git and CI.
47. **The context is focused.** `kalka context` prints only what the focus's work needs and names what it left out, so an agent can ask (`--term`) instead of guessing; `--full` keeps the whole paths. Context that repeats what the document or the repository already says costs an agent more than it helps, specifications that go stale mislead agents that trust them, and agents rarely notice what is missing: so the output adds nothing the focus says, says how current each part is, and names its gaps. Selection uses typed blocks and frontmatter only, and one matcher (`TermUses`).
48. **Siblings are named, never quoted.** A sibling that claims the same goal of the parent is listed with its state, so the boundaries of the work are visible; its content stays out, so a change to its body changes nothing in the context, and the lens and the Graph stay as they are.
49. **Samples, design and testdata are three things.** `samples/` is for people who use kalka: every folder reads as a project of its own. `design/` is the design of this project and is kept true with its code. `testdata/` holds what a test needs, and nobody has to find it instructive.
50. **kalka view in the browser has no server.** The page is static, and kalka runs in it. A server would see which plans people read, cost money, and need someone to look after it. The price is a download, which a limit in the build holds.
51. **The page does not compare a file with the default branch.** The plugin says when the lines changed since `base_sha`. That takes two or more requests for each reference, and GitHub gives a visitor 60 an hour. The commit is shown beside the lines instead.
52. **The page and `kalka view` share everything but the way they ask.** One package reads a folder from GitHub; the browser asks with its own `fetch`, because Go's HTTP client would add a third to the download, and the command with `gh` or over HTTP. No answer of kalka is written a second time for the page.
53. **A walkthrough is a block, not a document.** It explains one plan, so it is shared, reviewed and released with it, and cannot stay behind on its own.
54. **A walkthrough changes the plan's version, like every other text.** What was approved is what was read. An approval that lives on under a new story would say something nobody read.
55. **A stop cannot show a step of another plan.** The language has no such reference, and a trace is complete in itself. The story can name the other plan in words.
56. **No walkthrough is made up for a plan that has none.** One drawn from the steps would read them aloud, and nobody would have asked whether it is a good story.

### Future work

- **Several issues per blueprint**, and more than one site per tracker. One key keeps grouping and export unambiguous.
- **Plan diffs between versions** ("what changed since you last read it"). A release stores only the plan's hash, so showing the change needs the text of the version a reader last read, which `kalka` would have to keep locally for each reader.
- **Words missing from the glossary.** Flagging a word the glossary does not define needs to know which words are meant as domain terms; an inline marker such as `[[term]]` would make that explicit.
