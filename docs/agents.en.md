# Agent guide

[English](agents.en.md) · [简体中文](agents.md) · [Documentation index](README.md)

1. Inspect the [command index](reference/commands.json) and confirm options with the installed `zsvirt ... --help`. Resolve the authorized endpoint, context, resource UUID and task before running remote commands.
2. Pass an explicit `--context`. Use `-o json --error-format json` and parse stdout, stderr and the process exit code independently. Use stdin for secrets and a private `ZSVIRT_CONFIG` when running automated tests.
3. Query before mutation. Preview the exact target with `--uuid-only --dry-run`. Use `--yes` for the confirmed write, then observe the resource separately. If the outcome is unknown, read the resource and task state before retrying.

The structured error includes `code`, `message` and `exitCode`. Lifecycle errors can include `phase`. A failed lifecycle operation may also provide a structured result on stdout. Use `items[].outcome` to detect an unknown result and keep the result and diagnostic on separate streams.

Read-only flows should use a session or key scoped to the required inventories. Keep raw outputs and authentication material private. Share synthetic examples, approved summaries and links to the installed command reference.

## Install the operations Skill

Install `zsvirt-operations` from the CLI binary for Codex, Claude Code, Cursor, Copilot or DeepCode. Preview the destination with `--dry-run`. Project scope uses an existing directory, and custom agents use an explicit Skill parent in `--dest`. Use `--replace` for an upgrade. The result identifies the backup of the previous installation.

```sh
zsvirt skill install --agent codex --scope project --project "$PROJECT_DIR" --dry-run
zsvirt skill install --agent codex --scope project --project "$PROJECT_DIR" -o json
zsvirt skill export --agent workbuddy --file ./zsvirt-operations.zip -o json
```

Sign in to WorkBuddy desktop. Under Experts, Skills and Connectors, open Skills, then choose Add skill → Upload skill and select the exported ZIP. In Installed, look for **ZSVirt Operations** or **ZSVirt 运维**, depending on the display language. The Skill identifier is `zsvirt-operations`. Verify it with a read-only query using an authorized context. [WorkBuddy desktop Skills guide](https://www.workbuddy.cn/docs/workbuddy/From-Beginner-to-Expert-Guide/Function-Description/Skills-Market)

[CLI user guide](usage-en.md) · [Examples](../examples/README.en.md)

## Sandbox Skill

Install the tenant workflow alongside the management Skill. Omit the selector to keep the existing operations default. A tool can check the installed binary's version and the Sandbox command help without credentials.

```sh
zsvirt skill install --name zsvirt-sandbox --agent codex --scope project --project . --dry-run
zsvirt skill install --name zsvirt-sandbox --agent codex --scope project --project .
zsvirt skill export --name zsvirt-sandbox --agent workbuddy --file sandbox-skill.zip
```

The application supplies tenant credentials and an approved template or explicit handoff identity. Keep the instance ID, execution ID and last processed cursor for recovery. See the [Sandbox CLI migration guide](sandbox-migration.en.md).
