# Show a plan to somebody

Plans in a public repository on GitHub open in any browser, with nothing to install. Whoever gets the link sees the trace, what kalka finds in it, and the code beside each step.

## 1. Open the folder

Go to [kalka view](https://golbinski.github.io/kalka/view/) and paste the address of the folder from GitHub. Or write the page's address yourself:

```text
https://golbinski.github.io/kalka/view/?repo=example/library&path=docs/plans&ref=main
```

`path` is a folder or one file. `ref` is a branch, a tag or a commit; without it you see the default branch.

## 2. Copy the link

Go to what you want to show, a step for example, and choose *Copy link* at the top. The link holds the commit and not the branch, so it shows the same in a year, when the plan and the code have changed.

This is how it looks in an issue:

```text
A suite can wait forever when a test system does not start

The step that waits is C5, and the route to it is in the plan:
https://golbinski.github.io/kalka/view/?repo=example/library&path=docs/plans&ref=3f9c2a1b5d7e9f0a1c3e5b7d9f1a3c5e7b9d1f3a#/trace/nightly-tests.md/1?node=C5
```

A plan with a [walkthrough](walkthrough.md) can be shown to somebody who never saw one. Open the view *Walkthrough* and copy the link there. It opens at the stop you were at, with the code one click away:

```text
How we remind members, from the first step:
https://golbinski.github.io/kalka/view/?repo=example/library&path=docs/systems&ref=3f9c2a1b5d7e9f0a1c3e5b7d9f1a3c5e7b9d1f3a#/walkthrough/reminders.md/1/W1
```

## What it cannot do

- **Private repositories.** Open those on your own machine, where kalka uses your login of the `gh` program:

  ```sh
  kalka view https://github.com/example/library/tree/main/docs/plans
  ```

- **Many folders in a short time.** GitHub lets a visitor ask 60 times an hour, and each folder takes two of them. The page says when you can go on.
- **Answers.** The page only reads. Comments belong in the issue or the pull request, or in kalka when you [work as a team](team.md).

The page asks GitHub and nobody else, and keeps nothing of what it read.

Next: [work with an agent](../agents.md).
