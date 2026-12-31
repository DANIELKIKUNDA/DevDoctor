---
name: devdoctor
description: Checks that code changes respect the project's architecture with the local DevDoctor CLI. Use after every batch of code edits, before saying a task is done, before a commit or pull request, when starting a new project, and whenever the user mentions architecture rules, forbidden dependencies, import cycles or DevDoctor.
---

# DevDoctor

DevDoctor is a local, deterministic checker. It compares the code with rules the owner approved and gives one verdict: green, orange or red. It needs no account, no API key and no network.

Run it on your own initiative. The user should never have to ask.

## Before you write code

1. Read the `policy` field in `.devdoctor/guard.json`. `groups` gives the folders of each layer; `rules` gives what each layer must not use.
2. Find the layer of each file you will change, and place new files in the right layer.
3. If the request needs a forbidden dependency, say so before coding and propose a design that respects the rules.

## When to run it

- After each batch of edits to source files.
- Always before telling the user that work is finished.
- Before a commit or a pull request.

## How to run it

From the project folder, use the first command that exists:

| System | Command |
|---|---|
| Windows | `.devdoctor\run.cmd` |
| Linux, macOS | `sh .devdoctor/run.sh` |
| Any, if DevDoctor is on the PATH | `devdoctor guard` |

Add `--format agent-json` to `devdoctor guard` for structured output.

If none of them works, read [references/install.md](references/install.md). Do not claim that a check ran when it did not.

## What to do with the verdict

| Verdict | Exit code | Action |
|---|---|---|
| Green | 0 | Continue. Say that DevDoctor passed. |
| Orange | 14 | Nothing blocks. Fix what you can and report the rest to the user. |
| Red | 10 | Fix the code, then run it again. Do not say the task is done. |
| Error | 2 or 3 | Report the message. Never treat an error as a pass. |

Each finding gives a file, a line, a sentence and an action. Fix the cause, not the symptom. See [references/results.md](references/results.md) for worked examples.

After three attempts on the same finding, stop and explain the conflict to the user.

## Limits you must respect

- Never edit `.devdoctor/guard.json`, the DevDoctor blocks in instruction files, the Git hook or the GitHub workflow to obtain a green result. Only the owner changes the rules, in the DevDoctor window.
- Never use `git commit --no-verify`.
- Never move code to an unchecked folder, or hide an import behind computed text, to avoid a finding.
- DevDoctor checks structure. It does not prove that the software gives the right result: run the project's own tests too, and report both.

## First use in a project

If DevDoctor answers that the project is not configured, ask the user before changing anything:

> DevDoctor is not set up here. Shall I enable it with the recommended settings?

If the user agrees, run `devdoctor guard setup`. It refuses a project that already has rules. Otherwise it detects the architecture, records existing problems so that only new ones block, and adds the automatic checks.
