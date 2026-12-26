# Agents

An agent that works on a plan needs to know the kalka language and the commands. kalka carries that knowledge as an **agent guide**, and can bring it to Claude Code and GitHub Copilot CLI. An update of kalka then updates what your agents know.

```sh
kalka agents connect claude     # or copilot
```

Sessions that are open see it after a restart. In the app it is *Settings*, *Agents*.

## 1. What an agent gets

Three skills. An agent sees their descriptions, and reads a skill when it needs it.

| Skill | What for |
|---|---|
| `kalka` | The agent guide: write, check and implement a plan |
| `kalka-review` | Review a plan, when you ask for it |
| `kalka-walkthrough` | [Explain a plan or a piece of code step by step](guide/walkthrough.md), when you ask to be walked through it |

They call `kalka`, so it has to be on your `PATH`. On Windows the installer sees to that; on macOS it needs a link ([install.md](install.md#macos)). Without it kalka connects all the same and says what to do.

## 2. The commands

| Command | What it does |
|---|---|
| `kalka agents` | Shows for each tool whether it is there and connected, and the agent folder with its version |
| `kalka agents connect <claude\|copilot>` | Writes the agent folder and has the tool use it. Doing it again is fine |
| `kalka agents disconnect <claude\|copilot>` | Takes it out again, and removes the folder when no tool uses it any more |
| `kalka agents --check-after-edit on\|off` | The setting of section 4 |
| `kalka agents guide [-o <file>] [--force]` | Prints the guide, or writes it to a file |

All but `guide` take `--json`. They need no setup and no running kalka, so they are there for people who only use kalka in a repository too.

kalka runs the tool's own commands and never edits its settings files:

```sh
claude plugin marketplace add <folder>
claude plugin install kalka@kalka
```

and to disconnect:

```sh
claude plugin uninstall kalka@kalka
claude plugin marketplace remove kalka
```

For Copilot CLI they start with `copilot`, and one command disconnects:

```sh
copilot plugin marketplace remove kalka --force
```

Copilot CLI has to be recent enough to list its plugins as JSON (`copilot plugin list --json`); update it when kalka says that it does not know the option. When a tool is not found or its command fails, kalka prints the tool's message and the commands to run by hand. Before you connect a tool, kalka writes nothing and runs none of them.

## 3. The agent folder

`agents` in kalka's config folder: `~/.config/kalka/agents`, on Windows `%APPDATA%\kalka\agents`. The tools read it in place.

The first command of a newer kalka rewrites it, whichever command that is, and so does the app after an update. An older kalka leaves it, and so does a build of your own; `kalka agents connect` always writes it. The folder is kalka's: a file of yours in it is removed.

`kalka doctor` has a row `agents`. It warns when a tool is connected and the folder is missing or behind, or `kalka` is not on the `PATH`.

## 4. Check files after each edit

Off until you turn it on, for all connected tools together. When an agent saves a kalka file, the tool runs `kalka check --hook`, and the agent is told the errors at once, in the lines `kalka check` prints.

Only `blocking` and `error` are told. A plan in progress always has warnings, notes and divergences. The check runs after the tools an agent edits files with, so a file that a shell command writes is not checked. Files that are not kalka's are left alone: those without a `kalka_` key and without a typed block. Whatever goes wrong in the check itself is silent, so it never stops an agent.

`kalka check --hook` reads the tool's JSON from standard input: the edited file is `tool_input.file_path` from Claude Code and `toolArgs.path` from Copilot CLI, or every file its `apply_patch` names, which it uses with some models.

## 5. Agents elsewhere

A cloud agent, or a teammate without kalka, cannot read a folder on your computer. Put the guide in the repository for them:

```sh
kalka agents guide -o .claude/skills/kalka/SKILL.md     # Claude Code
kalka agents guide -o .github/skills/kalka/SKILL.md     # Copilot
```

Write it again with `--force` after an update of kalka.

**Copilot in VS Code** has an experimental setting for a local folder. Give it the path of `agents/plugins/kalka`; kalka does not change the settings of VS Code:

```json
"chat.pluginLocations": { "/home/ola/.config/kalka/agents/plugins/kalka": true }
```
